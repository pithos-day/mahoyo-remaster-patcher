package main

import (
	"os"
	"testing"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/cut71b"
)

// 手元のゲームデータから実際に作り、ゲーム内で動作を確かめたファイルと同じになることを確かめる。
// ゲームのデータはリポジトリに無いので、次の 2 つを指定したときだけ動く。
//
//	MAHOYO_KIRIKIRI   原作のインストールフォルダ
//	MAHOYO_STOCK_HFA  リマスター版の未改変の data01100.hfa
func TestPatchedArchiveHash(t *testing.T) {
	kirikiri, stock := os.Getenv("MAHOYO_KIRIKIRI"), os.Getenv("MAHOYO_STOCK_HFA")
	if kirikiri == "" || stock == "" {
		t.Skip("MAHOYO_KIRIKIRI と MAHOYO_STOCK_HFA が未設定")
	}
	ks, err := readScenario(kirikiri)
	if err != nil {
		t.Fatal(err)
	}
	if got := hashOf(ks); got != cut71b.KSHash {
		t.Errorf("7-1b.ks のハッシュ = %s", got)
	}
	archive, err := os.ReadFile(stock)
	if err != nil {
		t.Fatal(err)
	}
	if got := hashOf(archive); got != cut71b.ArchiveHash {
		t.Fatalf("未改変の data01100.hfa ではない: %s", got)
	}
	out, warnings, err := cut71b.Patch(ks, archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("変換時の注意: %v", warnings)
	}
	if got := hashOf(out); got != cut71b.PatchedHash {
		t.Errorf("作った data01100.hfa のハッシュ = %s\n挙動を変えたなら、ゲーム内で確かめてから PatchedHash を更新する", got)
	}
}
