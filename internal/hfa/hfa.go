// Package hfa は Steam 版のアーカイブ (data*.hfa, "HUNEXGGEFA10") を読み書きする。
//
//	[12] "HUNEXGGEFA10", u32 件数
//	件数 × 0x80 バイトのエントリ: 名前 [0x60], u32 オフセット, u32 サイズ, 予約 [0x18]
//	データ本体（オフセットは 16 + 0x80*件数 からの相対）
package hfa

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	magic     = "HUNEXGGEFA10"
	entrySize = 0x80
	nameSize  = 0x60
)

// Archive はメモリに読み込んだアーカイブ。
type Archive struct {
	raw   []byte
	count int
}

// Parse はアーカイブ全体のバイト列から目次を読む。
func Parse(raw []byte) (*Archive, error) {
	if len(raw) < 16 || string(raw[:12]) != magic {
		return nil, errors.New(magic + " ではない")
	}
	n := int(binary.LittleEndian.Uint32(raw[12:]))
	if 16+entrySize*n > len(raw) {
		return nil, errors.New("目次が途中で切れている")
	}
	a := &Archive{raw: raw, count: n}
	for i := 0; i < n; i++ {
		if off, size := a.span(i); off+size > len(raw) {
			return nil, fmt.Errorf("%s: データが範囲外", a.name(i))
		}
	}
	return a, nil
}

func (a *Archive) entry(i int) []byte { return a.raw[16+entrySize*i : 16+entrySize*(i+1)] }

func (a *Archive) name(i int) string {
	e := a.entry(i)[:nameSize]
	if z := bytes.IndexByte(e, 0); z >= 0 {
		e = e[:z]
	}
	return string(e)
}

// span はデータ本体の絶対位置とサイズを返す。
func (a *Archive) span(i int) (off, size int) {
	e := a.entry(i)
	base := 16 + entrySize*a.count
	return base + int(binary.LittleEndian.Uint32(e[nameSize:])), int(binary.LittleEndian.Uint32(e[nameSize+4:]))
}

// Read は名前でファイルを探し、中身をそのまま返す（多くは LenZu 圧縮されている）。
func (a *Archive) Read(name string) ([]byte, error) {
	for i := 0; i < a.count; i++ {
		if a.name(i) == name {
			off, size := a.span(i)
			return a.raw[off : off+size], nil
		}
	}
	return nil, fmt.Errorf("%s がアーカイブにない", name)
}

// Replace は repl に名前があるファイルだけ中身を差し替えた新しいアーカイブを作る。
// 並び順とエントリの予約領域は元のまま保つ。
func (a *Archive) Replace(repl map[string][]byte) ([]byte, error) {
	found := map[string]bool{}
	index := append([]byte(nil), a.raw[:16+entrySize*a.count]...)
	var body []byte
	for i := 0; i < a.count; i++ {
		off, size := a.span(i)
		blob := a.raw[off : off+size]
		if b, ok := repl[a.name(i)]; ok {
			blob, found[a.name(i)] = b, true
		}
		e := index[16+entrySize*i:]
		binary.LittleEndian.PutUint32(e[nameSize:], uint32(len(body)))
		binary.LittleEndian.PutUint32(e[nameSize+4:], uint32(len(blob)))
		body = append(body, blob...)
	}
	for name := range repl {
		if !found[name] {
			return nil, fmt.Errorf("%s がアーカイブにない", name)
		}
	}
	return append(index, body...), nil
}
