// Package hcs は Steam 版のスクリプト（展開後の .chs, "HunexCompiledScriptVer1.00"）を扱う。
//
// 0x30 バイトのヘッダのあとに u32 の列（命令列）が続き、その後ろに文字列プールがある。
// 命令は逆ポーランド記法で、引数を積んでから命令番号を置く。
//
//	0, 値        整数の引数（値 0x80000000 は「指定なし」）
//	3, オフセット  文字列の引数（オフセットは 0x30 からの相対）
//	1, アドレス   命令列内のアドレス（0x30 からの相対バイト位置）
//	0x7f, ファイル名のオフセット, 行番号   元ソースの位置を示す印。命令の区切りに使える
package hcs

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
)

const (
	HeaderSize = 0x30
	magic      = "HunexCompiledScriptVer1.00"

	TagInt  = 0    // 整数の引数
	TagAddr = 1    // 命令列内のアドレス
	TagStr  = 3    // 文字列の引数
	Mark    = 0x7f // ソース位置の印
	Unset   = 0x80000000

	OpAdd = 0x20 // a + b
	OpSub = 0x21 // a - b
)

// Script は展開後のスクリプト全体。Words はヘッダより後ろ全部を u32 として読んだもの
// （文字列プールの部分も含む）。
type Script struct {
	Raw   []byte
	Words []uint32
}

// Parse は展開後のスクリプトを読む。
func Parse(raw []byte) (*Script, error) {
	if !bytes.HasPrefix(raw, []byte(magic)) || len(raw) < HeaderSize {
		return nil, errors.New(magic + " ではない")
	}
	n := (len(raw) - HeaderSize) / 4
	s := &Script{Raw: raw, Words: make([]uint32, n)}
	for i := range s.Words {
		s.Words[i] = binary.LittleEndian.Uint32(raw[HeaderSize+4*i:])
	}
	return s, nil
}

// StringAt は 0x30 からの相対オフセットにある NUL 終端文字列を返す。
func (s *Script) StringAt(off uint32) string {
	p := HeaderSize + int(off)
	if p >= len(s.Raw) {
		return ""
	}
	e := bytes.IndexByte(s.Raw[p:], 0)
	if e < 0 {
		e = len(s.Raw) - p
	}
	return string(s.Raw[p : p+e])
}

// Markers はソース位置の印（0x7f, ファイル名, 行）がある語の位置を並べる。
func (s *Script) Markers() []int {
	var out []int
	for i, x := range s.Words {
		if x != Mark || i+2 >= len(s.Words) {
			continue
		}
		o := s.Words[i+1]
		if o == 0 || int(o) >= len(s.Raw)-HeaderSize {
			continue
		}
		if st := s.StringAt(o); strings.HasSuffix(st, ".hss") || strings.HasSuffix(st, ".h") {
			out = append(out, i)
		}
	}
	return out
}

// Arg は命令の引数 1 個。
type Arg struct {
	Kind ArgKind
	Int  int    // KindInt の値
	Str  string // KindStr の値
	Op   uint32 // KindExpr の演算（OpAdd / OpSub）
	A, B *Arg   // KindExpr の両辺
}

type ArgKind int

const (
	KindInt ArgKind = iota
	KindUnset
	KindStr
	KindExpr
)

func Int(v int) Arg    { return Arg{Kind: KindInt, Int: v} }
func Str(s string) Arg { return Arg{Kind: KindStr, Str: s} }

// U は「指定なし」の引数。
var U = Arg{Kind: KindUnset}

// Expr は a (op) b の式を引数にする。
func Expr(op uint32, a, b Arg) Arg { return Arg{Kind: KindExpr, Op: op, A: &a, B: &b} }

// Neg1 は -1（0 - 1 の式で表す）。
var Neg1 = Expr(OpSub, Int(0), Int(1))

// Op は命令 1 個。Code が 0x140（本文の表示）のときは Text と Mode を使い、Args は使わない。
type Op struct {
	Code uint32
	Args []Arg
	Text string // 0x140: 表示する文字列（"$009005" のようなテキスト番号の並び）
	Mode int    // 0x140: 0 = 続けて表示, 1 = クリック待ち, 2 = ページ末
}

// OpText は本文を表示する命令の番号。
const OpText = 0x140
