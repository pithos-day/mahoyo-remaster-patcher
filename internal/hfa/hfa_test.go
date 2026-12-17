package hfa

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// build はテスト用のアーカイブを作る。予約領域には目印の値を入れておく。
func build(files [][2]string) []byte {
	out := append([]byte(magic), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(out[12:], uint32(len(files)))
	var body []byte
	for n, f := range files {
		e := make([]byte, entrySize)
		copy(e, f[0])
		binary.LittleEndian.PutUint32(e[nameSize:], uint32(len(body)))
		binary.LittleEndian.PutUint32(e[nameSize+4:], uint32(len(f[1])))
		e[nameSize+8] = byte(0xa0 + n)
		out = append(out, e...)
		body = append(body, f[1]...)
	}
	return append(out, body...)
}

func TestReadAndReplace(t *testing.T) {
	raw := build([][2]string{{"a.chs", "AAAA"}, {"b.chs", "BB"}, {"c.chs", "CCCCCC"}})
	a, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := a.Read("b.chs"); err != nil || string(b) != "BB" {
		t.Fatalf("b.chs = %q, %v", b, err)
	}
	out, err := a.Replace(map[string][]byte{"b.chs": []byte("longer than before")})
	if err != nil {
		t.Fatal(err)
	}
	// 差し替えた結果は、最初からその中身で作ったアーカイブと同じになる（並び順と予約領域は元のまま）
	if want := build([][2]string{{"a.chs", "AAAA"}, {"b.chs", "longer than before"}, {"c.chs", "CCCCCC"}}); !bytes.Equal(out, want) {
		t.Error("差し替え後のアーカイブが想定と違う")
	}
	if !bytes.Equal(raw, build([][2]string{{"a.chs", "AAAA"}, {"b.chs", "BB"}, {"c.chs", "CCCCCC"}})) {
		t.Error("元のバイト列が書き換わった")
	}
}

func TestErrors(t *testing.T) {
	raw := build([][2]string{{"a.chs", "AAAA"}})
	a, _ := Parse(raw)
	if _, err := a.Read("none"); err == nil {
		t.Error("無いファイルを読めた")
	}
	if _, err := a.Replace(map[string][]byte{"none": nil}); err == nil {
		t.Error("無いファイルを差し替えられた")
	}
	if _, err := Parse(raw[:len(raw)-2]); err == nil {
		t.Error("途中で切れたアーカイブを受け入れた")
	}
	if _, err := Parse([]byte("something else entirely")); err == nil {
		t.Error("別形式を受け入れた")
	}
}
