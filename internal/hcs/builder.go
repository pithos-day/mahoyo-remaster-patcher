package hcs

// Word は組み立て中の語。文字列プールや飛び先の位置は最後まで決まらないので、種類を付けて持つ。
type Word struct {
	Kind WordKind
	V    uint32 // WordPlain: 値そのもの, WordPool: プール先頭からのオフセット, WordLabel: ラベル番号
}

type WordKind int

const (
	WordPlain WordKind = iota
	WordPool           // 文字列プール内の位置（プール先頭からの相対）
	WordLabel          // 命令列内の飛び先
)

func W(v uint32) Word { return Word{V: v} }

// Pool は文字列プール。既存のプールの後ろに新しい文字列を足していく。
type Pool struct {
	Bytes []byte
	added map[string]uint32
}

func NewPool(b []byte) *Pool {
	return &Pool{Bytes: append([]byte(nil), b...), added: map[string]uint32{}}
}

// Add は文字列を足してその位置を返す。同じ文字列を 2 度足しても 1 個だけ入る。
func (p *Pool) Add(s string) Word {
	off, ok := p.added[s]
	if !ok {
		off = uint32(len(p.Bytes))
		p.Bytes = append(append(p.Bytes, s...), 0)
		p.added[s] = off
	}
	return Word{Kind: WordPool, V: off}
}

// Encode は引数 1 個を語の列にする。
func (p *Pool) Encode(a Arg) []Word {
	switch a.Kind {
	case KindUnset:
		return []Word{W(TagInt), W(Unset)}
	case KindStr:
		return []Word{W(TagStr), p.Add(a.Str)}
	case KindExpr:
		out := append(p.Encode(*a.A), p.Encode(*a.B)...)
		return append(out, W(a.Op))
	}
	if a.Int < 0 { // 負の数は 0 - n の式で表す
		return []Word{W(TagInt), W(0), W(TagInt), W(uint32(-a.Int)), W(OpSub)}
	}
	return []Word{W(TagInt), W(uint32(a.Int))}
}
