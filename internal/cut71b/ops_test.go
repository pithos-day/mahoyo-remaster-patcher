package cut71b

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/golden"
	"github.com/pithos-day/mahoyo-remaster-patcher/internal/kag"
)

// 変換した命令列を、参照実装の命令列と 1 個ずつ比べる（バイト列の比較より原因が分かりやすい）。
func TestOpsGolden(t *testing.T) {
	want := goldenOps(t)
	var rc recipe
	if err := json.Unmarshal(recipeJSON, &rc); err != nil {
		t.Fatal(err)
	}
	text, err := decodeKS(golden.Read(t, "7-1b.ks"))
	if err != nil {
		t.Fatal(err)
	}
	c := kag.NewCtx(&rc.Recipe)
	c.AnimNext = rc.AnimFirst
	tw := &textWriter{rc: &rc}
	if err := kag.Translate(text, c, tw.line); err != nil {
		t.Fatal(err)
	}
	c.ClearAll()
	c.Flush(0, true)
	c.StopAllSE(500)
	c.ResetWindow(windowAfter71)
	for n := 0; n < len(want) && n < len(c.Ops); n++ {
		if !reflect.DeepEqual(want[n], c.Ops[n]) {
			a, _ := json.Marshal(want[n])
			b, _ := json.Marshal(c.Ops[n])
			t.Fatalf("命令 %d が違う\n 正解: %s\n 結果: %s", n, a, b)
		}
	}
	if len(want) != len(c.Ops) {
		t.Errorf("命令数が違う: 正解 %d, 結果 %d", len(want), len(c.Ops))
	}
	if len(c.Warn) != 0 {
		t.Errorf("警告: %v", c.Warn)
	}
}
