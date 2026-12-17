package xp3

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/cxdec"
)

// 原作のインストールフォルダを MAHOYO_KIRIKIRI に指定したときだけ動く。
// 暗号化されたファイルを何本か取り出し、目次のチェックサムと合うことを確かめる。
func TestReadEncrypted(t *testing.T) {
	dir := os.Getenv("MAHOYO_KIRIKIRI")
	if dir == "" {
		t.Skip("MAHOYO_KIRIKIRI が未設定")
	}
	table, err := cxdec.LoadTableFromGame(dir)
	if err != nil {
		t.Fatal(err)
	}
	dec := cxdec.NewDecoder(table)
	a, err := Open(filepath.Join(dir, "data.xp3"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	n := 0
	for name, e := range a.entries {
		if !e.Encrypted {
			continue
		}
		if _, err := a.Read(name, dec); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		n++
	}
	if n < 1000 {
		t.Errorf("暗号化されたファイルが少なすぎる: %d", n)
	}
	ks, err := a.Read("scenario/7-1b.ks", dec)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(ks)
	if got := hex.EncodeToString(sum[:]); got != "30cb1055658e28a81be3ef24ad1edbb6228f41e76a0b7e37cb68b82cc26affe6" {
		t.Errorf("7-1b.ks のハッシュが違う: %s", got)
	}
}
