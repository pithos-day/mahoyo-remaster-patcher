package lenzu

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	noise := make([]byte, 20000)
	rng.Read(noise)
	// スクリプトに近い形: 短い語の繰り返しに、ところどころ違う値が混ざる
	var words []byte
	for n := 0; n < 3000; n++ {
		words = append(words, byte(n%7), 0, 0, 0, byte(rng.Intn(3)), 0, 0, 0)
	}
	cases := map[string][]byte{
		"空":      nil,
		"1 バイト":  {1},
		"同じ値":    bytes.Repeat([]byte{7}, 1000),
		"短い繰り返し": []byte("abcabcabcabc hello hello hello"),
		"乱数":     noise,
		"語の繰り返し": words,
		// 後方参照の最大長 (129) と最大距離 (16385) をまたぐ
		"長い一致": append(append(bytes.Repeat([]byte("xyz"), 100), noise[:maxDist+10]...), bytes.Repeat([]byte("xyz"), 100)...),
	}
	for name, d := range cases {
		c := Compress(d)
		if !IsCompressed(c) {
			t.Errorf("%s: 識別子が付いていない", name)
		}
		got, err := Decompress(c)
		if err != nil || !bytes.Equal(got, d) {
			t.Errorf("%s: 往復で一致しない (len=%d, err=%v)", name, len(d), err)
		}
	}
}

func TestCompressShrinksRepetition(t *testing.T) {
	d := bytes.Repeat([]byte("0123456789abcdef"), 500)
	if c := Compress(d); len(c) > len(d)/10 {
		t.Errorf("繰り返しが縮んでいない: %d → %d", len(d), len(c))
	}
}

func TestDecompressRejectsBrokenData(t *testing.T) {
	c := Compress([]byte("hello hello hello hello"))
	c[len(c)-1] ^= 0xff
	if _, err := Decompress(c); err == nil {
		t.Error("壊れたデータを受け入れた")
	}
	if _, err := Decompress([]byte("not lenzu")); err == nil {
		t.Error("LenZu でないデータを受け入れた")
	}
}
