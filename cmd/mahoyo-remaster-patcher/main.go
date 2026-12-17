// mahoyo-remaster-patcher は、リマスター版「魔法使いの夜」(Steam) で没シーン 7-1b を
// 再生できるようにする data01100.hfa を作る。原作（2012 年の PC 版）のシナリオを使うので、
// 原作のインストールフォルダが必要。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/cut71b"
	"github.com/pithos-day/mahoyo-remaster-patcher/internal/cxdec"
	"github.com/pithos-day/mahoyo-remaster-patcher/internal/xp3"
)

const (
	kirikiriArchive = "data.xp3" // 原作のシナリオが入っているアーカイブ
	remasterExe     = "WoH.exe"
)

func main() {
	kirikiri := flag.String("kirikiri", "", "原作のインストールフォルダ（data.xp3 がある場所）")
	remaster := flag.String("remaster", "", "リマスター版のインストールフォルダ（WoH.exe がある場所）")
	outDir := flag.String("o", ".", "作った "+cut71b.ArchiveName+" の出力先フォルダ")
	force := flag.Bool("force", false, "動作を確かめた版と違うファイルでも続ける")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "使い方: mahoyo-remaster-patcher -kirikiri <原作のフォルダ> -remaster <リマスター版のフォルダ> [-o <出力先>]")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *kirikiri == "" || *remaster == "" || flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*kirikiri, *remaster, *outDir, *force); err != nil {
		fmt.Fprintln(os.Stderr, "エラー:", err)
		os.Exit(1)
	}
}

func hashOf(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// checker は入力ファイルが動作を確かめた版かどうかを調べる。-force なら違っても警告だけにする。
type checker struct{ force bool }

func (c checker) check(label string, data []byte, want, hint string) error {
	if hashOf(data) == want {
		return nil
	}
	if c.force {
		fmt.Fprintf(os.Stderr, "警告: %s が動作を確かめた版と違います。%s\n", label, hint)
		return nil
	}
	return fmt.Errorf("%s が動作を確かめた版と違います。%s\nそれでも試すなら -force を付けてください", label, hint)
}

// readScenario は原作のアーカイブから 7-1b.ks を取り出す。
func readScenario(kirikiri string) ([]byte, error) {
	table, err := cxdec.LoadTableFromGame(kirikiri)
	if err != nil {
		return nil, fmt.Errorf("%w\n原作のフォルダを指定してください", err)
	}
	a, err := xp3.Open(filepath.Join(kirikiri, kirikiriArchive))
	if err != nil {
		return nil, err
	}
	defer a.Close()
	return a.Read(cut71b.ScenarioName, cxdec.NewDecoder(table))
}

func run(kirikiri, remaster, outDir string, force bool) error {
	c := checker{force}
	ks, err := readScenario(kirikiri)
	if err != nil {
		return err
	}
	if err := c.check("原作の "+cut71b.ScenarioName, ks, cut71b.KSHash, "原作の版が違う可能性があります。"); err != nil {
		return err
	}

	inPath := filepath.Join(remaster, cut71b.ArchiveName)
	outPath := filepath.Join(outDir, cut71b.ArchiveName)
	// 元のファイルを上書きしない
	if in, err1 := os.Stat(inPath); err1 == nil {
		if o, err2 := os.Stat(outPath); err2 == nil && os.SameFile(in, o) {
			return errors.New("出力先がリマスター版のフォルダです。元のファイルを上書きしないよう、別のフォルダを -o で指定してください")
		}
	}
	archive, err := os.ReadFile(inPath)
	if err != nil {
		return err
	}
	if hashOf(archive) == cut71b.PatchedHash {
		return errors.New(inPath + " はすでにパッチ済みです。元のファイルに戻してから実行してください")
	}
	if err := c.check(inPath, archive, cut71b.ArchiveHash, "改変済みか、ゲームの版が違う可能性があります。"); err != nil {
		return err
	}
	exe, err := os.ReadFile(filepath.Join(remaster, remasterExe))
	if err != nil {
		return err
	}
	// 演出のアニメーション番号と画像名は exe の中の表に依存する
	if err := c.check(remasterExe, exe, cut71b.ExeHash, "ゲームが更新されていると、演出が崩れたり止まったりする恐れがあります。"); err != nil {
		return err
	}

	out, warnings, err := cut71b.Patch(ks, archive)
	if err != nil {
		return err
	}
	for _, w := range warnings {
		fmt.Fprintln(os.Stderr, "変換時の注意:", w)
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(outPath, out, 0o644); err != nil {
		return err
	}
	fmt.Printf("作成しました: %s\n", outPath)
	if hashOf(out) == cut71b.PatchedHash {
		fmt.Println("動作を確かめたファイルと同じ内容です。")
	}
	fmt.Printf(`
入れ方:
  1. ゲームを終了する
  2. %s を別の場所にコピーして保存する（元に戻すときに使う）
  3. 作成したファイルで上書きする
`, inPath)
	return nil
}
