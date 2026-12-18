package cut71b

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/hfa"
	"github.com/pithos-day/mahoyo-remaster-patcher/internal/lenzu"
)

// リマスター版のファイル名と、その中で差し替えるスクリプト名。
const (
	ArchiveName = "data01100.hfa"
	script71    = "7_1.chs"
	script71B   = "7_1b.chs"
)

// 原作のアーカイブ内のシナリオ名。
const ScenarioName = "scenario/7-1b.ks"

// 動作を確かめた入力と出力の SHA-256。
const (
	KSHash      = "30cb1055658e28a81be3ef24ad1edbb6228f41e76a0b7e37cb68b82cc26affe6" // 原作の 7-1b.ks
	ArchiveHash = "0145e8c22ce39117621cc74cbe4fdacc1b33309c0c3ab5ee1dde8b9b32e2341a" // 未改変の data01100.hfa
	PatchedHash = "122b4d7f41502538aa3401c965c2b296522c24bb29d0351a40c007901f8f5020" // このツールが作る data01100.hfa
	ExeHash     = "7a718cfca3fccafd9d7984e41206473a6152098d6e0f7374c52abf1581b6ad9a" // WoH.exe（アニメーション番号と画像名はこの版のもの）
	// 本文の入った data00200.hfa（簡易版のページの分け方はこの本文の長さで決まる）
	TextArchiveHash = "80a0f082b5d4deeb88aca122de519807e9f8b2b21b31697fa3b612fb02733475"
	TextOnlyHash    = "da90f7c4dbe46e5971e2704e626a3e309da5aa6623366f70f0a40ee6acaaedf9" // このツールが作る簡易版の data01100.hfa
)

// リマスター版の本文が入っているファイルと、その中の日本語の本文の名前。
const (
	TextArchiveName = "data00200.hfa"
	textFile        = "script_text_ja.ctd"
)

// Patch は原作の 7-1b.ks（アーカイブから取り出したまま）と未改変の data01100.hfa から、
// 没シーンを再生できる data01100.hfa を作る。
func Patch(ks, archive []byte) (out []byte, warnings []string, err error) {
	return patch(archive, func(stock71, stock71b []byte) (*Scripts, error) {
		return Build(ks, stock71, stock71b)
	})
}

// PatchTextOnly は原作を使わず、未改変の data01100.hfa と本文の入った data00200.hfa から、
// 没シーンを本文とボイスだけで再生する data01100.hfa を作る。
func PatchTextOnly(archive, textArchive []byte) ([]byte, error) {
	ta, err := hfa.Parse(textArchive)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", TextArchiveName, err)
	}
	packed, err := ta.Read(textFile)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", TextArchiveName, err)
	}
	text, err := lenzu.Decompress(packed)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", textFile, err)
	}
	out, _, err := patch(archive, func(stock71, stock71b []byte) (*Scripts, error) {
		return BuildTextOnly(SplitTexts(text), stock71, stock71b)
	})
	return out, err
}

// patch は data01100.hfa の 7_1 と 7_1b を、build が作ったスクリプトに差し替える。
func patch(archive []byte, build func(stock71, stock71b []byte) (*Scripts, error)) (out []byte, warnings []string, err error) {
	a, err := hfa.Parse(archive)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", ArchiveName, err)
	}
	read := func(name string) ([]byte, error) {
		b, err := a.Read(name)
		if err != nil {
			return nil, err
		}
		if b, err = lenzu.Decompress(b); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		return b, nil
	}
	stock71, err := read(script71)
	if err != nil {
		return nil, nil, err
	}
	stock71b, err := read(script71B)
	if err != nil {
		return nil, nil, err
	}
	s, err := build(stock71, stock71b)
	if err != nil {
		return nil, nil, err
	}
	repl := map[string][]byte{script71: lenzu.Compress(s.S71), script71B: lenzu.Compress(s.S71B)}
	// 圧縮したものが展開で元に戻ることを確かめてから組み込む
	for name, want := range map[string][]byte{script71: s.S71, script71B: s.S71B} {
		if got, err := lenzu.Decompress(repl[name]); err != nil || !bytes.Equal(got, want) {
			return nil, nil, errors.New(name + ": 圧縮結果を展開して元に戻らない")
		}
	}
	out, err = a.Replace(repl)
	return out, s.Warnings, err
}
