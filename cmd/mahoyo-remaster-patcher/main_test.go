package main

import (
	"os"
	"testing"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/cut71b"
)

// 手元のゲームデータから実際に作り、ゲーム内で動作を確かめたファイルと同じになることを確かめる。
// ゲームのデータはリポジトリに無いので、環境変数で場所を指定したときだけ動く。
//
//	MAHOYO_KIRIKIRI   原作のインストールフォルダ
//	MAHOYO_STOCK_HFA  リマスター版の未改変の data01100.hfa
//	MAHOYO_TEXT_HFA   リマスター版の data00200.hfa（簡易版のテストで使う）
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

// 原作を使わない簡易版も、ゲーム内で動作を確かめたファイルと同じになることを確かめる。
func TestTextOnlyArchiveHash(t *testing.T) {
	stock, text := os.Getenv("MAHOYO_STOCK_HFA"), os.Getenv("MAHOYO_TEXT_HFA")
	if stock == "" || text == "" {
		t.Skip("MAHOYO_STOCK_HFA と MAHOYO_TEXT_HFA が未設定")
	}
	archive, err := os.ReadFile(stock)
	if err != nil {
		t.Fatal(err)
	}
	texts, err := os.ReadFile(text)
	if err != nil {
		t.Fatal(err)
	}
	if got := hashOf(texts); got != cut71b.TextArchiveHash {
		t.Fatalf("想定した版の data00200.hfa ではない: %s", got)
	}
	out, err := cut71b.PatchTextOnly(archive, texts)
	if err != nil {
		t.Fatal(err)
	}
	if got := hashOf(out); got != cut71b.TextOnlyHash {
		t.Errorf("作った data01100.hfa のハッシュ = %s\n挙動を変えたなら、ゲーム内で確かめてから TextOnlyHash を更新する", got)
	}
}
