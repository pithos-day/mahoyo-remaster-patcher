package cut71b

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/hcs"
)

// 製品版に残っている 7_1b.chs は、冒頭の初期化と末尾の後始末だけを持つ「枠」になっている。
// 枠の命令列は 0x260 バイトで、その直後から文字列プールが始まる。
const stubPoolStart = 0x260

// 書庫から再生しているとき 1 になる変数。
const varArchiveMode = 24

// 組み立てた命令に付ける行番号の開始値（枠が使う行番号と重ならない値）。
const firstLine = 1000

// assemble は枠（製品版の 7_1b）の本文部分を ops に置き換えたスクリプトを作る。
//
//	枠の冒頭 → ops → 既読フラグを立てる命令 → 書庫なら終了 → 7_2 へジャンプ → 枠の末尾
//
// 枠にはページ 0 として「黒い背景を出す」だけの本文が入っている。keepBlank が偽ならそれも
// ops で置き換え、真なら残してその後ろに ops を続ける。
func assemble(stub []byte, ops []hcs.Op, keepBlank bool) ([]byte, error) {
	s, err := hcs.Parse(stub)
	if err != nil {
		return nil, err
	}
	nCode := stubPoolStart / 4
	if len(s.Words) < nCode || !bytes.HasPrefix(stub[hcs.HeaderSize+stubPoolStart:], []byte("img0408")) {
		return nil, errors.New("7_1b の枠が想定と違う")
	}
	old := s.Words[:nCode]
	pool := hcs.NewPool(stub[hcs.HeaderSize+stubPoolStart:])

	// 枠を印ごとの断片に分ける
	var marks []int
	for _, m := range s.Markers() {
		if m < nCode {
			marks = append(marks, m)
		}
	}
	if len(marks) == 0 {
		return nil, errors.New("7_1b の枠に行の印がない")
	}
	header := old[:marks[0]]
	pieces := make([][]uint32, len(marks))
	for k, a := range marks {
		e := nCode
		if k+1 < len(marks) {
			e = marks[k+1]
		}
		pieces[k] = old[a:e]
	}
	find := func(pred func(p []uint32) bool) (int, error) {
		for k, p := range pieces {
			if len(p) >= 3 && pred(p) {
				return k, nil
			}
		}
		return 0, errors.New("7_1b の枠に目印の命令がない")
	}
	// ページ 0 の開始（0x12a 0）。ここから先が置き換える本文
	kPage0, err := find(func(p []uint32) bool {
		return len(p) == 6 && p[5] == 0x12a && p[4] == 0 && p[3] == 0
	})
	if err != nil {
		return nil, err
	}
	// 既読フラグを立てる命令（0x128 58）。ここから先は残す
	kFlag, err := find(func(p []uint32) bool { return p[len(p)-1] == 0x128 && p[len(p)-2] == 0x3a })
	if err != nil {
		return nil, err
	}

	file := hcs.Word{Kind: hcs.WordPool, V: old[marks[0]+1] - stubPoolStart}
	line := uint32(firstLine)
	instr := func(ws ...hcs.Word) []hcs.Word {
		line++
		return append([]hcs.Word{hcs.W(hcs.Mark), file, hcs.W(line)}, ws...)
	}
	w := hcs.W

	var body [][]hcs.Word
	seq := uint32(0) // 本文の通し番号
	for _, op := range ops {
		if op.Code == hcs.OpText {
			so := pool.Add(op.Text)
			ws := []hcs.Word{w(0x7b), w(0x12345678), w(seq), so,
				w(0), w(uint32(op.Mode)), w(0), w(1), w(0), w(0), w(0), w(0), w(hcs.TagStr), so, w(hcs.OpText)}
			if op.Mode == 2 {
				ws = append(ws, w(0x141))
			}
			body = append(body, instr(ws...))
			seq++
			continue
		}
		var ws []hcs.Word
		for _, a := range op.Args {
			ws = append(ws, pool.Encode(a)...)
		}
		body = append(body, instr(append(ws, w(op.Code))...))
	}
	// 次のスクリプトへ: 0xf6 0; 0xf3 '7_2'
	jump := instr(w(0), w(0), w(0xf6), w(hcs.TagStr), pool.Add("7_2"), w(0xf3))
	// 書庫モードなら終了: if (変数24 == 1) { 0xf4 }。製品版の 7_1 の末尾にあるものと同じ並び。
	// 7_1 側のこの分岐は無効にしてあるので、書庫の「7_1」は 7_1B まで再生してから戻る。
	toJump := hcs.Word{Kind: hcs.WordLabel}
	arch := instr(w(0), w(varArchiveMode), w(0), w(0), w(0xea), w(0), w(1), w(0x30), w(hcs.TagAddr), toJump, w(0x19), w(0))
	arch = append(arch, instr(w(0xf4), w(hcs.TagAddr), toJump, w(0x18))...)

	type piece struct {
		old []uint32   // 枠から持ってきた断片（プール位置の付け替えが要る）
		new []hcs.Word // 新しく作った断片
	}
	intro := kPage0
	if keepBlank {
		intro = kFlag
	}
	seqn := []piece{{old: header}}
	for _, p := range pieces[:intro] {
		seqn = append(seqn, piece{old: p})
	}
	for _, p := range body {
		seqn = append(seqn, piece{new: p})
	}
	seqn = append(seqn, piece{old: pieces[kFlag]}, piece{new: arch})
	jumpAt := len(seqn)
	seqn = append(seqn, piece{new: jump})
	for _, p := range pieces[kFlag+1:] {
		seqn = append(seqn, piece{old: p})
	}

	total := 0
	for _, p := range seqn {
		total += len(p.old) + len(p.new)
	}
	newPool := uint32(total * 4)
	oldEnd := uint32(len(stub) - hcs.HeaderSize)

	code := make([]uint32, 0, total)
	var labels []int
	var jumpAddr uint32
	for k, p := range seqn {
		if k == jumpAt {
			jumpAddr = uint32(len(code) * 4)
		}
		for j, x := range p.old {
			// 文字列（3, オフセット）と印（0x7f, ファイル名）のオフセットだけ新しいプール位置に直す
			if j > 0 && x >= stubPoolStart && x < oldEnd && (p.old[j-1] == hcs.TagStr || p.old[j-1] == hcs.Mark) {
				x = x - stubPoolStart + newPool
			}
			code = append(code, x)
		}
		for _, x := range p.new {
			switch x.Kind {
			case hcs.WordPool:
				code = append(code, newPool+x.V)
			case hcs.WordLabel:
				labels = append(labels, len(code))
				code = append(code, 0)
			default:
				code = append(code, x.V)
			}
		}
	}
	for _, i := range labels {
		code[i] = jumpAddr
	}

	out := append([]byte(nil), stub[:hcs.HeaderSize]...)
	for _, x := range code {
		out = binary.LittleEndian.AppendUint32(out, x)
	}
	return append(out, pool.Bytes...), nil
}

// patch71 は製品版の 7_1 を、終わったあと 7_2 ではなく 7_1B へ進むように書き換える。
//
//  1. 末尾のジャンプ先 '7_2' を '7_1B' にする
//  2. 書庫モードの終了分岐（変数24 == 1）を、成り立たない比較（== 2）にして無効にする
//
// 大きさを変えないよう、新しい名前 "7_1B" は使われていないエラー文言の末尾を削って置く。
func patch71(stock []byte) ([]byte, error) {
	d := append([]byte(nil), stock...)
	s, err := hcs.Parse(d)
	if err != nil {
		return nil, err
	}
	w := s.Words
	jump := -1
	for j := 0; j+3 < len(w); j++ {
		if w[j] == 0xf6 && w[j+1] == hcs.TagStr && w[j+3] == 0xf3 && s.StringAt(w[j+2]) == "7_2" {
			if jump >= 0 {
				return nil, errors.New("7_1: 7_2 へのジャンプが複数ある")
			}
			jump = j
		}
	}
	if jump < 0 {
		return nil, errors.New("7_1: 7_2 へのジャンプがない")
	}
	msg, keep := []byte("指定されたラベルは見つかりませんでした。"), []byte("指定されたラベルは見つかりません")
	mp := bytes.Index(d, append(append([]byte(nil), msg...), 0))
	if mp < 0 {
		return nil, errors.New("7_1: 名前を置く場所がない")
	}
	name := []byte("7_1B\x00")
	repl := append(append(append([]byte(nil), keep...), 0), name...)
	repl = append(repl, make([]byte, len(msg)+1-len(repl))...)
	copy(d[mp:], repl)
	put := func(word int, v uint32) { binary.LittleEndian.PutUint32(d[hcs.HeaderSize+4*word:], v) }
	put(jump+2, uint32(mp+len(keep)+1-hcs.HeaderSize))

	check := []uint32{0, varArchiveMode, 0, 0, 0xea, 0, 1, 0x30}
	hit := -1
	for i := 0; i+len(check) <= len(w); i++ {
		ok := true
		for k, c := range check {
			if w[i+k] != c {
				ok = false
				break
			}
		}
		if ok {
			if hit >= 0 {
				return nil, errors.New("7_1: 書庫モードの分岐が複数ある")
			}
			hit = i
		}
	}
	if hit < 0 {
		return nil, fmt.Errorf("7_1: 書庫モードの分岐がない")
	}
	put(hit+6, 2)
	return d, nil
}
