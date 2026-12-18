// Package cut71b は、没シーン 7-1b（「その、二時間前の話」）をリマスター版で再生できるようにする。
//
// リマスター版には 7_1b の本文（テキスト番号 8961〜9170）とボイス、演出用のアニメーションが
// 残っているが、スクリプト 7_1b.chs は中身の無い枠だけになっている。原作のシナリオ 7-1b.ks の
// 演出命令を変換して枠に流し込み、7_1 の終わりから 7_1B へ進むようにつなぐ。
package cut71b

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/hcs"
	"github.com/pithos-day/mahoyo-remaster-patcher/internal/kag"
)

// recipe.json は原作の名前とリマスターの名前・番号の対応表。画像の見た目を照合して決めたもの。
// 原作側の名前は kag.Key で直したキーだけを載せ、このシーンで使う項目に絞ってある。
//
//go:embed recipe.json
var recipeJSON []byte

type recipe struct {
	kag.Recipe
	// AnimFirst..AnimEnd-1 は WoH.exe に残っている 7-1b 用アニメーションの番号（スクリプト内の順）。
	AnimFirst int `json:"anim_first"`
	AnimEnd   int `json:"anim_end"`
	// TextIDs は原作の本文 1 行ごとの、リマスターのテキスト番号（1 行が複数に分かれることがある）。
	TextIDs [][]int `json:"text_ids"`
	// Voices はテキスト番号 → ボイス名。
	Voices map[string]string `json:"voices"`
}

// リマスターの命令番号。
const (
	opVoice        = 0x1a0
	opVoiceBacklog = 0x1a8 // 読み進めるときは鳴らさず、バックログから再生できるボイス
)

// 駒鳥のボイス名の接頭辞。
const robinVoicePrefix = "BA0_"

// 7_1 が終わった時点のテキストウィンドウの種類。7_2 の見た目が変わらないよう最後に戻す。
const windowAfter71 = 2

// Scripts は差し替えるスクリプト（展開後）。
type Scripts struct {
	S71, S71B []byte
	Warnings  []string
}

// Build は原作の 7-1b.ks と製品版の 7_1 / 7_1b（展開後）から、差し替えるスクリプトを作る。
func Build(ks, stock71, stock71b []byte) (*Scripts, error) {
	var rc recipe
	if err := json.Unmarshal(recipeJSON, &rc); err != nil {
		return nil, err
	}
	text, err := decodeKS(ks)
	if err != nil {
		return nil, err
	}
	c := kag.NewCtx(&rc.Recipe)
	c.AnimNext = rc.AnimFirst
	tw := &textWriter{rc: &rc}
	if err := kag.Translate(text, c, tw.line); err != nil {
		return nil, err
	}
	if tw.next != len(rc.TextIDs) {
		return nil, fmt.Errorf("本文の行数が合わない（%d 行を想定、%d 行を変換）", len(rc.TextIDs), tw.next)
	}
	if c.AnimNext != rc.AnimEnd {
		return nil, fmt.Errorf("アニメーションの数が合わない（%d 個を想定、%d 個を変換）", rc.AnimEnd-rc.AnimFirst, c.AnimNext-rc.AnimFirst)
	}
	// 画面と音を片付け、ウィンドウを 7_1 終了時の状態に戻す
	c.ClearAll()
	c.Flush(0, true)
	c.StopAllSE(500)
	c.ResetWindow(windowAfter71)

	s71b, err := assemble(stock71b, c.Ops, false)
	if err != nil {
		return nil, err
	}
	s71, err := patch71(stock71)
	if err != nil {
		return nil, err
	}
	return &Scripts{S71: s71, S71B: s71b, Warnings: c.Warn}, nil
}

// decodeKS は原作のシナリオ（BOM 付き UTF-16LE、改行 CRLF）を文字列にする。
func decodeKS(b []byte) (string, error) {
	if len(b) < 2 || b[0] != 0xff || b[1] != 0xfe || len(b)%2 != 0 {
		return "", errors.New("7-1b.ks が UTF-16LE ではない")
	}
	u := make([]uint16, (len(b)-2)/2)
	for n := range u {
		u[n] = uint16(b[2+2*n]) | uint16(b[3+2*n])<<8
	}
	return strings.ReplaceAll(string(utf16.Decode(u)), "\r\n", "\n"), nil
}

// voiceOp はボイス v を、本文 line に付けるときの命令を返す。
// 駒鳥の「意訳」: 地の文に付いた駒鳥のボイスは、製品版では別命令になっている。
func voiceOp(v, line string) uint32 {
	if strings.HasPrefix(v, robinVoicePrefix) && !strings.ContainsAny(line, "『』") {
		return opVoiceBacklog
	}
	return opVoice
}

var (
	clickEndRe = regexp.MustCompile(`\[l\](\[r\])?$`)
	waitEndRe  = regexp.MustCompile(`\[wait[^\]]*time=(\d+)[^\]]*\](\[r\])?$`)
)

// textWriter は原作の本文 1 行を、リマスターの本文表示命令にする。
// 本文そのものはリマスター側のテキスト番号（"$009005"）で参照する。
type textWriter struct {
	rc    *recipe
	next  int    // 次に使う TextIDs の位置
	carry string // 次の本文命令の先頭に付ける文字列（クリック待ち無しで改行した行の続き）
}

func (w *textWriter) line(c *kag.Ctx, l string, last bool) error {
	if w.next >= len(w.rc.TextIDs) {
		return errors.New("本文の行が想定より多い")
	}
	ids := w.rc.TextIDs[w.next]
	w.next++

	r := strings.TrimRightFunc(l, unicode.IsSpace)
	click := clickEndRe.MatchString(r) // [l] で終わる = クリック待ち
	wait := waitEndRe.FindStringSubmatch(r)
	waitThenBreak := wait != nil && wait[2] != "" // [wait ...][r] で終わる
	// [r] だけで終わる行は、クリックを待たずに次の行へ続く
	plainBreak := strings.HasSuffix(r, "[r]") && !click && wait == nil

	for n, id := range ids {
		final := n == len(ids)-1
		if v, ok := w.rc.Voices[strconv.Itoa(id)]; ok {
			c.Emit(voiceOp(v, l), hcs.Int(0), hcs.Str(v))
		}
		st := w.carry
		if n > 0 {
			st += "@x"
		}
		st += fmt.Sprintf("$%06d", id)
		w.carry = ""
		if final && plainBreak && !last {
			w.carry = st + "\n"
			continue
		}
		mode := 0
		switch {
		case final && waitThenBreak:
			st += "@n"
			mode = 1
		case final && last:
			mode = 2
		case final && click:
			mode = 1
		}
		c.Text(st, mode)
	}
	if wait != nil {
		ms, _ := strconv.Atoi(wait[1])
		c.Wait(ms)
		if waitThenBreak {
			w.carry = "\n"
		}
	}
	return nil
}
