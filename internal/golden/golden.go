// Package golden は、手元のゲームデータから作った正解ファイルをテストで読むための補助。
//
// ゲーム由来のファイルはリポジトリに入れない。環境変数 MAHOYO_GOLDEN に
// 正解ファイルのフォルダを指定したときだけテストが動く。
package golden

import (
	"os"
	"path/filepath"
	"testing"
)

// Read は正解ファイルを読む。MAHOYO_GOLDEN が未設定ならテストをスキップする。
func Read(t *testing.T, name string) []byte {
	t.Helper()
	dir := os.Getenv("MAHOYO_GOLDEN")
	if dir == "" {
		t.Skip("MAHOYO_GOLDEN が未設定")
	}
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
