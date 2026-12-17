package hfa

import (
	"bytes"
	"testing"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/golden"
)

func TestReplaceGolden(t *testing.T) {
	a, err := Parse(golden.Read(t, "data01100.stock.hfa"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.Replace(map[string][]byte{
		"7_1.chs":  golden.Read(t, "7_1.chs"),
		"7_1b.chs": golden.Read(t, "7_1b.chs"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, golden.Read(t, "data01100.hfa")) {
		t.Error("組み直したアーカイブが正解と一致しない")
	}
}
