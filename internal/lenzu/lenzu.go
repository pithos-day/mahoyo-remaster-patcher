// Package lenzu は "LenZuCompressor" 形式（ハフマン符号 + LZ77）を展開・圧縮する。
//
// MahoyoHDRepack（nike4613, GPLv3）の LenZuCompressorFile.Managed.cs を移植したもの。
// https://github.com/nike4613/MahoyoHDRepack
package lenzu

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// Header はファイル先頭 0x20 バイトの識別子。
var Header = []byte("LenZuCompressor\x001\x00\x00\x000\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00")

// IsCompressed は b が LenZu 形式かどうかを返す。
func IsCompressed(b []byte) bool { return bytes.HasPrefix(b, Header) }

type bitReader struct {
	b   []byte
	pos int // ビット位置
}

func (r *bitReader) bit() int {
	if r.pos>>3 >= len(r.b) {
		r.pos++
		return 0
	}
	v := int(r.b[r.pos>>3]>>(7-(r.pos&7))) & 1
	r.pos++
	return v
}

func (r *bitReader) be(n int) uint64 {
	var v uint64
	for i := 0; i < n; i++ {
		v = v<<1 | uint64(r.bit())
	}
	return v
}

// le は ceil(bits/8) バイトをリトルエンディアンで読む（各バイトは MSB から）。
func (r *bitReader) le(bits int) uint64 {
	nb := (bits-1)/8 + 1
	var v uint64
	for i := 0; i < nb; i++ {
		v |= r.be(8) << (8 * i)
	}
	return v
}

func (r *bitReader) atEnd() bool { return r.pos>>3 >= len(r.b) }

// Checksum は展開後データのチェックサム。
func Checksum(d []byte) uint64 {
	l := [4]uint64{0xe9, 0x115, 0x137, 0x1b1}
	var c uint64
	for i, x := range d {
		c = (c + uint64(x)) * l[i&3]
	}
	return c
}

// Decompress は LenZu 形式を展開し、チェックサムを確かめる。
func Decompress(f []byte) ([]byte, error) {
	if !IsCompressed(f) || len(f) < 0x20+22 {
		return nil, errors.New("LenZuCompressor ではない")
	}
	body := f[0x20:]
	usz := int(binary.LittleEndian.Uint32(body))
	csum := uint64(binary.LittleEndian.Uint32(body[4:]))<<32 | uint64(binary.LittleEndian.Uint32(body[8:]))
	o := body[16:22]
	bs := &bitReader{b: body[22:]}
	htb := int(max(o[1], o[2]))
	lowbits := int(o[4])
	base := int(o[5])

	// ハフマン木を作る
	first := 1 << htb
	maxent := (first + 1) * first / 2
	cv := make([]uint64, maxent)
	c1 := make([]int, maxent)
	c2 := make([]int, maxent)
	bv := make([]int, maxent)
	for i := range c1 {
		c1[i], c2[i], bv[i] = -1, -1, -1
	}
	mb := (htb + 7) / 8
	n := int(bs.le(mb))
	if n == 0 {
		n = first
	}
	readIdx := true
	if first*4 < (mb+4)*n {
		readIdx, n = false, first
	}
	for i := 0; i < n; i++ {
		idx := i
		if readIdx {
			idx = int(bs.le(mb))
		}
		if idx >= maxent {
			return nil, errors.New("ハフマン表の添字が範囲外")
		}
		cv[idx] = bs.le(32)
	}
	start := -1
	for cur := first; cur < maxent; cur++ {
		i1, i2 := -1, -1
		v1, v2 := uint64(1)<<62, uint64(1)<<62
		for i := 0; i < cur; i++ {
			v := cv[i]
			if v != 0 && bv[i] == -1 {
				if v2 > v {
					v2, i2 = v, i
				}
				if v1 > v {
					i2, v2 = i1, v1
					v1, i1 = v, i
				}
			}
		}
		if i1 < 0 || i2 < 0 {
			if i1 >= 0 && cur <= first {
				bv[i1] = 1
			}
			start = cur
			break
		}
		cv[cur] = cv[i2] + cv[i1]
		c2[cur], c1[cur] = i1, i2
		bv[i1], bv[i2] = 1, 0
	}
	if start < 0 {
		start = maxent - 1
	}
	huff := func() (int, error) {
		if first < start {
			e := start - 1
			for e >= first {
				b := bs.bit()
				switch {
				case bv[c1[e]] == b:
					e = c1[e]
				case bv[c2[e]] == b:
					e = c2[e]
				default:
					return 0, errors.New("ハフマン符号が不正")
				}
			}
			return e, nil
		}
		for i := start - 1; i >= 0; i-- {
			if cv[i] != 0 {
				bs.bit()
				return i, nil
			}
		}
		return 0, errors.New("ハフマン表が空")
	}

	out := make([]byte, 0, usz)
	for len(out) < usz && !bs.atEnd() {
		isRef := bs.bit()
		ln, err := huff()
		if err != nil {
			return nil, err
		}
		if isRef == 1 {
			ln += base
			hi, err := huff()
			if err != nil {
				return nil, err
			}
			var lo uint64
			if lowbits > 0 {
				lo = bs.be(lowbits)
			}
			dist := int(lo|uint64(hi)<<lowbits) + base
			if dist > len(out) {
				return nil, errors.New("後方参照が範囲外")
			}
			for k := 0; k < ln && len(out) < usz; k++ {
				out = append(out, out[len(out)-dist])
			}
		} else {
			for k := 0; k < ln+1 && len(out) < usz; k++ {
				out = append(out, byte(bs.be(8)))
			}
		}
	}
	if Checksum(out) != csum {
		return nil, errors.New("チェックサムが一致しない")
	}
	return out, nil
}
