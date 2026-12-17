package lenzu

import (
	"bytes"
	"testing"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/golden"
)

func TestRoundTrip(t *testing.T) {
	for _, d := range [][]byte{nil, {1}, bytes.Repeat([]byte{7}, 1000), []byte("abcabcabcabc hello hello hello")} {
		got, err := Decompress(Compress(d))
		if err != nil || !bytes.Equal(got, d) {
			t.Errorf("往復で一致しない: len=%d err=%v", len(d), err)
		}
	}
}

func TestCompressGolden(t *testing.T) {
	for _, n := range []string{"7_1", "7_1b"} {
		if got := Compress(golden.Read(t, n+".dec")); !bytes.Equal(got, golden.Read(t, n+".chs")) {
			t.Errorf("%s: 圧縮結果が正解と一致しない", n)
		}
	}
}
