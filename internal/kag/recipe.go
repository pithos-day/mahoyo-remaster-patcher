// Package kag は原作（吉里吉里 / KAG）のシナリオを、Steam 版スクリプトの命令列に変換する。
//
// 原作の画像名・立ち絵名をリマスターのどの画像に当てるか、といった対応は Recipe で外から渡す。
package kag

import (
	"crypto/sha256"
	"encoding/hex"
)

// Key は原作側の名前を、対応表を引くためのキーにする（SHA-256 の先頭 8 バイトの 16 進表記）。
//
// 対応表には原作の素材名そのものを載せず、このキーだけを載せる。変換時は利用者の手元の
// シナリオから読んだ名前をキーに直して引くので、表に名前が無くても困らない。
func Key(name string) string {
	s := sha256.Sum256([]byte(name))
	return hex.EncodeToString(s[:8])
}

// Recipe は 1 シーンの変換に必要な対応表。画像や本文そのものは含まない。
// 「原作の〜名」で引く表のキーは、どれも Key で直したもの。値はリマスター側の名前や番号。
type Recipe struct {
	// Images は原作の画像名 → リマスターの画像名。
	Images map[string]string `json:"images"`
	// Sprites は原作の立ち絵名（服・ポーズ・表情の組）→ [リマスターの立ち絵名, 決め方]。
	Sprites map[string][2]string `json:"sprites"`
	// Dims は原作の画像名 → [基準 Y, 基準 X, 幅, 高さ]。背景や切り抜きの位置計算に使う。
	Dims map[string][4]int `json:"dims"`
	// BlurNames は exe に登録されている、リマスターのぼかし済み画像の名前（"<名前>_BB_BB"）。
	BlurNames []string `json:"blur_names"`
	Tables    Tables   `json:"tables"`
}

// Tables は原作の指定値をリマスターの値に直す表。
type Tables struct {
	BGM    map[string]int     `json:"bgm"` // 原作の曲名 → 曲番号
	Effect map[string][2]int  `json:"eff"` // 原作の effect 名 → 色調補正 [色, 種類]
	Env    map[string]*[2]int `json:"env"` // 原作の背景名 → その場面の立ち絵にかける色調補正（null = かけない）
	Type   map[string]int     `json:"typ"` // type（合成方法の番号）→ 合成番号。キーは番号のまま
	Z      map[string]int     `json:"z"`   // index（重なり順）→ Z 値。キーは番号のまま
}

// find は原作側の名前で表を引く。
func find[V any](m map[string]V, name string) (V, bool) {
	v, ok := m[Key(name)]
	return v, ok
}
