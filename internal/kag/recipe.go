// Package kag は原作（吉里吉里 / KAG）のシナリオを、Steam 版スクリプトの命令列に変換する。
//
// 原作の画像名・立ち絵名をリマスターのどの画像に当てるか、といった対応は Recipe で外から渡す。
package kag

// Recipe は 1 シーンの変換に必要な対応表。画像や本文そのものは含まず、名前と番号だけを持つ。
type Recipe struct {
	// Images は原作の画像名 → リマスターの画像名（対応なしは null）。
	Images map[string]*string `json:"images"`
	// Sprites は原作の立ち絵名（"青子制服01a(近)|e" など）→ [リマスターの立ち絵名, 決め方]。
	Sprites map[string][2]string `json:"sprites"`
	// Dims は原作の画像名 → [基準 Y, 基準 X, 幅, 高さ]。背景や切り抜きの位置計算に使う。
	Dims map[string][4]int `json:"dims"`
	// BlurNames は exe に登録されている、ぼかし済み画像（"<名前>_BB_BB"）などの名前。
	BlurNames []string `json:"blur_names"`
	Tables    Tables   `json:"tables"`
}

// Tables は原作の指定値をリマスターの値に直す表。
type Tables struct {
	BGM    map[string]int     `json:"bgm"` // 曲名 → 曲番号
	Effect map[string][2]int  `json:"eff"` // effect 名 → 色調補正 [色, 種類]
	Env    map[string]*[2]int `json:"env"` // 背景名 → その場面の立ち絵にかける色調補正
	Type   map[string]int     `json:"typ"` // type（合成方法）→ 合成番号
	Z      map[string]int     `json:"z"`   // index（重なり順）→ Z 値
}
