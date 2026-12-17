package lenzu

import (
	"encoding/binary"
)

// 圧縮時の固定パラメータ（製品版のスクリプトと同じ設定）。
const (
	huffBits = 7             // 符号化する値は 0..127
	lowBits  = 7             // 距離の下位ビット数
	baseLen  = 2             // 長さ・距離に足される基準値
	nSym     = 1 << huffBits // 128
	maxLen   = nSym - 1 + baseLen
	maxDist  = ((nSym-1)<<lowBits | (1<<lowBits - 1)) + baseLen
	maxChain = 64
)

type token struct {
	lit  []byte // リテラル列（1..128 バイト）。nil なら後方参照
	n, d int    // 後方参照の長さと距離
}

type bitWriter struct {
	b    []byte
	nbit int
}

func (w *bitWriter) bit(v int) {
	if w.nbit&7 == 0 {
		w.b = append(w.b, 0)
	}
	if v != 0 {
		w.b[len(w.b)-1] |= 0x80 >> (w.nbit & 7)
	}
	w.nbit++
}

func (w *bitWriter) put(v, n int) {
	for i := n - 1; i >= 0; i-- {
		w.bit(v >> i & 1)
	}
}

func (w *bitWriter) code(c []byte) {
	for _, b := range c {
		w.bit(int(b))
	}
}

// parse は LZ77 の貪欲法でトークン列を作る（3 バイトのハッシュチェーン）。
func parse(data []byte) []token {
	n := len(data)
	var toks []token
	var lit []byte
	flush := func() {
		for k := 0; k < len(lit); k += nSym {
			toks = append(toks, token{lit: lit[k:min(k+nSym, len(lit))]})
		}
		lit = nil
	}
	heads := map[[3]byte]int{}
	prevs := make([]int, n)
	ins := func(p int) {
		if p+3 <= n {
			k := [3]byte{data[p], data[p+1], data[p+2]}
			if h, ok := heads[k]; ok {
				prevs[p] = h
			} else {
				prevs[p] = -1
			}
			heads[k] = p
		}
	}
	for i := 0; i < n; {
		best, bd := 0, 0
		if i+3 <= n {
			c, ok := heads[[3]byte{data[i], data[i+1], data[i+2]}]
			if !ok {
				c = -1
			}
			for chain := 0; c >= 0 && chain < maxChain; chain++ {
				dist := i - c
				if dist > maxDist {
					break
				}
				if dist >= baseLen {
					l, m := 0, min(maxLen, n-i)
					for l < m && data[c+l] == data[i+l] {
						l++
					}
					if l > best {
						best, bd = l, dist
					}
					if l == m {
						break
					}
				}
				c = prevs[c]
			}
		}
		if best >= 3 {
			flush()
			toks = append(toks, token{n: best, d: bd})
			for p := i; p < i+best; p++ {
				ins(p)
			}
			i += best
		} else {
			lit = append(lit, data[i])
			ins(i)
			i++
		}
	}
	flush()
	return toks
}

// buildCodes は展開側と同じ手順でハフマン木を作り、値ごとの符号（0/1 の列）を返す。
func buildCodes(weights []uint64) [][]byte {
	first := nSym
	maxent := (first + 1) * first / 2
	cv := make([]uint64, maxent)
	copy(cv, weights)
	c1 := make([]int, maxent)
	c2 := make([]int, maxent)
	bv := make([]int, maxent)
	for i := range c1 {
		c1[i], c2[i], bv[i] = -1, -1, -1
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
			start = cur
			break
		}
		cv[cur] = cv[i2] + cv[i1]
		c2[cur], c1[cur] = i1, i2
		bv[i1], bv[i2] = 1, 0
	}
	codes := make([][]byte, first)
	var walk func(n int, pre []byte)
	walk = func(n int, pre []byte) {
		if n < first {
			codes[n] = append([]byte(nil), pre...)
			return
		}
		walk(c1[n], append(pre, byte(bv[c1[n]])))
		walk(c2[n], append(pre, byte(bv[c2[n]])))
	}
	walk(start-1, nil)
	return codes
}

// Compress は data を LenZu 形式に圧縮する。Decompress で元に戻る。
func Compress(data []byte) []byte {
	toks := parse(data)
	freq := make([]uint64, nSym)
	for _, t := range toks {
		if t.lit != nil {
			freq[len(t.lit)-1]++
		} else {
			freq[t.n-baseLen]++
			freq[(t.d-baseLen)>>lowBits]++
		}
	}
	// 木を作るには 2 種類以上の値が要る
	var nz []int
	for k, f := range freq {
		if f != 0 {
			nz = append(nz, k)
		}
	}
	if len(nz) < 2 {
		a, b := 0, 1
		if len(nz) == 1 {
			a, b = (nz[0]+1)%nSym, (nz[0]+2)%nSym
		}
		freq[a]++
		freq[b]++
	}
	codes := buildCodes(freq)

	w := &bitWriter{}
	w.put(nSym, 8) // 件数 0x80 = 全 128 個の重みを順に並べる
	for _, f := range freq {
		var le [4]byte
		binary.LittleEndian.PutUint32(le[:], uint32(f))
		for _, b := range le {
			w.put(int(b), 8)
		}
	}
	for _, t := range toks {
		if t.lit != nil {
			w.bit(0)
			w.code(codes[len(t.lit)-1])
			for _, b := range t.lit {
				w.put(int(b), 8)
			}
		} else {
			d := t.d - baseLen
			w.bit(1)
			w.code(codes[t.n-baseLen])
			w.code(codes[d>>lowBits])
			w.put(d&(1<<lowBits-1), lowBits)
		}
	}
	body := append([]byte{6, 7, 7, 14, lowBits, baseLen}, w.b...)
	cs := Checksum(data)
	total := 0x30 + len(body)
	out := append([]byte(nil), Header...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(data)))
	out = binary.LittleEndian.AppendUint32(out, uint32(cs>>32))
	out = binary.LittleEndian.AppendUint32(out, uint32(cs))
	out = binary.LittleEndian.AppendUint32(out, uint32(total+total/8+0x100))
	return append(out, body...)
}
