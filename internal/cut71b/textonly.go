package cut71b

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/hcs"
)

// 原作が無いときに作る簡易版。演出（背景・立ち絵・音楽・効果音）は付けず、
// 黒い背景に本文とボイスだけを流す。本文はリマスター版に入っているものを番号で参照し、
// どこでページを分けるかは本文の長さからこのツールが決める。

const opPage = 0x12a // ページの開始

// 1 ページに収める量。日本語の本文で確かめた値。
const (
	pageCols = 26 // 1 行に入る文字数
	pageRows = 6  // 1 ページに入る行数
)

// rubyRe は「<本文|ルビ>」の形のルビ指定。
var rubyRe = regexp.MustCompile(`<([^|>]*)\|[^>]*>`)

// rowsOf は本文 1 行が画面で何行になるかを返す。
func rowsOf(text string) int {
	n := utf8.RuneCountInString(rubyRe.ReplaceAllString(text, "$1"))
	if n == 0 {
		return 1
	}
	return (n + pageCols - 1) / pageCols
}

// quoteDepth は text を読み終えた時点で、開いたままの「」『』の数を返す。
func quoteDepth(depth int, text string) int {
	for _, r := range text {
		switch r {
		case '「', '『':
			depth++
		case '」', '』':
			if depth > 0 {
				depth--
			}
		}
	}
	return depth
}

// paginate は本文の行（lines[n] が n 行目の文字列）をページに分け、各ページの行番号を返す。
//
// ページは pageRows 行に収める。台詞（「」『』）が複数の行にまたがるときは、その途中では
// 分けない。1 つの台詞だけで 1 ページを超えるときに限り、行の切れ目で分ける。
func paginate(lines []string) [][]int {
	// 途中で分けない行のまとまりを作る
	var blocks [][]int
	depth := 0
	for n, l := range lines {
		if depth == 0 {
			blocks = append(blocks, nil)
		}
		blocks[len(blocks)-1] = append(blocks[len(blocks)-1], n)
		depth = quoteDepth(depth, l)
	}

	var pages [][]int
	var cur []int
	used := 0
	flush := func() {
		if len(cur) > 0 {
			pages = append(pages, cur)
			cur, used = nil, 0
		}
	}
	for _, b := range blocks {
		rows := 0
		for _, n := range b {
			rows += rowsOf(lines[n])
		}
		if used+rows > pageRows {
			flush()
		}
		if rows <= pageRows {
			cur = append(cur, b...)
			used += rows
			continue
		}
		// 1 ページに入らない台詞は行ごとに詰める
		for _, n := range b {
			if r := rowsOf(lines[n]); used+r > pageRows {
				flush()
			}
			cur = append(cur, n)
			used += rowsOf(lines[n])
		}
	}
	flush()
	return pages
}

// SplitTexts はリマスター版の本文ファイル（展開後。UTF-8、1 行が 1 つの本文で改行は CRLF）を
// テキスト番号で引ける形にする。
func SplitTexts(b []byte) []string { return strings.Split(string(b), "\r\n") }

// BuildTextOnly はリマスター版の本文（texts[番号]）と製品版の 7_1 / 7_1b（展開後）から、
// 本文とボイスだけの簡易版のスクリプトを作る。
func BuildTextOnly(texts []string, stock71, stock71b []byte) (*Scripts, error) {
	var rc recipe
	if err := json.Unmarshal(recipeJSON, &rc); err != nil {
		return nil, err
	}
	// 本文 1 行ぶん（原作で 1 行だったものは、リマスターで分かれていても続けて表示する）
	lines := make([]string, len(rc.TextIDs))
	for n, ids := range rc.TextIDs {
		for _, id := range ids {
			if id < 0 || id >= len(texts) {
				return nil, fmt.Errorf("本文ファイルにテキスト %d がない", id)
			}
			lines[n] += texts[id]
		}
		if lines[n] == "" {
			return nil, fmt.Errorf("本文ファイルのテキスト %d が空", ids[0])
		}
	}

	var ops []hcs.Op
	for p, page := range paginate(lines) {
		// 枠に残したページ 0（黒い背景を出すだけ）の続きなので 1 から数える
		ops = append(ops, hcs.Op{Code: opPage, Args: []hcs.Arg{hcs.Int(p + 1)}})
		for k, n := range page {
			ids := rc.TextIDs[n]
			for j, id := range ids {
				if v, ok := rc.Voices[strconv.Itoa(id)]; ok {
					ops = append(ops, hcs.Op{Code: voiceOp(v, lines[n]), Args: []hcs.Arg{hcs.Int(0), hcs.Str(v)}})
				}
				st := fmt.Sprintf("$%06d", id)
				if j > 0 {
					st = "@x" + st
				}
				mode := 1 // クリック待ち
				if k == len(page)-1 && j == len(ids)-1 {
					mode = 2 // ページの最後
				}
				ops = append(ops, hcs.Op{Code: hcs.OpText, Text: st, Mode: mode})
			}
		}
	}

	s71b, err := assemble(stock71b, ops, true)
	if err != nil {
		return nil, err
	}
	s71, err := patch71(stock71)
	if err != nil {
		return nil, err
	}
	return &Scripts{S71: s71, S71B: s71b}, nil
}
