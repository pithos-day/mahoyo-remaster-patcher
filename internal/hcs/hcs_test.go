package hcs

import (
	"encoding/binary"
	"reflect"
	"testing"
)

func script(words []uint32, pool string) []byte {
	raw := make([]byte, HeaderSize)
	copy(raw, magic)
	for _, w := range words {
		raw = binary.LittleEndian.AppendUint32(raw, w)
	}
	return append(raw, pool...)
}

func TestMarkers(t *testing.T) {
	// 語 8 個（32 バイト）の後ろにプール。"a.hss" は 32、"img" は 38
	words := []uint32{Mark, 32, 1, TagStr, 38, 0x240, Mark, 38}
	s, err := Parse(script(words, "a.hss\x00img\x00\x00\x00\x00"))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.StringAt(38); got != "img" {
		t.Errorf("StringAt = %q", got)
	}
	// 2 個目の 0x7f はファイル名を指していないので印ではない
	if got := s.Markers(); !reflect.DeepEqual(got, []int{0}) {
		t.Errorf("Markers = %v", got)
	}
	if _, err := Parse([]byte("not a script")); err == nil {
		t.Error("別形式を受け入れた")
	}
}

func TestEncode(t *testing.T) {
	p := NewPool([]byte("old\x00"))
	plain := func(v ...uint32) []Word {
		var out []Word
		for _, x := range v {
			out = append(out, W(x))
		}
		return out
	}
	cases := []struct {
		name string
		arg  Arg
		want []Word
	}{
		{"整数", Int(5), plain(TagInt, 5)},
		{"負の数は 0 - n", Int(-30), plain(TagInt, 0, TagInt, 30, OpSub)},
		{"指定なし", U, plain(TagInt, Unset)},
		{"式", Expr(OpAdd, Int(136), Int(7)), plain(TagInt, 136, TagInt, 7, OpAdd)},
		{"-1", Neg1, plain(TagInt, 0, TagInt, 1, OpSub)},
		{"文字列は既存プールの後ろ", Str("CC"), []Word{W(TagStr), {Kind: WordPool, V: 4}}},
		{"同じ文字列は使い回す", Str("CC"), []Word{W(TagStr), {Kind: WordPool, V: 4}}},
		{"別の文字列はその後ろ", Str("img"), []Word{W(TagStr), {Kind: WordPool, V: 7}}},
	}
	for _, c := range cases {
		if got := p.Encode(c.arg); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, 想定 %v", c.name, got, c.want)
		}
	}
	if string(p.Bytes) != "old\x00CC\x00img\x00" {
		t.Errorf("プール = %q", p.Bytes)
	}
}
