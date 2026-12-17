package cut71b

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/hcs"
	"github.com/pithos-day/mahoyo-remaster-patcher/internal/kag"
)

func TestRecipeIsConsistent(t *testing.T) {
	var rc recipe
	if err := json.Unmarshal(recipeJSON, &rc); err != nil {
		t.Fatal(err)
	}
	// 本文の番号は first_text..last_text を抜けなく 1 回ずつ使う
	var raw struct {
		F int `json:"first_text"`
		L int `json:"last_text"`
	}
	if err := json.Unmarshal(recipeJSON, &raw); err != nil {
		t.Fatal(err)
	}
	next := raw.F
	for _, ids := range rc.TextIDs {
		for _, id := range ids {
			if id != next {
				t.Fatalf("本文の番号が連続していない: %d の次が %d", next-1, id)
			}
			next++
		}
	}
	if next-1 != raw.L {
		t.Errorf("最後の番号 = %d, 想定 %d", next-1, raw.L)
	}
	if rc.AnimEnd <= rc.AnimFirst || len(rc.Voices) == 0 || len(rc.Sprites) == 0 {
		t.Error("対応表が空")
	}
}

func TestDecodeKS(t *testing.T) {
	// BOM, "あ", CR, LF, "b"
	got, err := decodeKS([]byte{0xff, 0xfe, 0x42, 0x30, '\r', 0, '\n', 0, 'b', 0})
	if err != nil || got != "あ\nb" {
		t.Errorf("%q, %v", got, err)
	}
	if _, err := decodeKS([]byte("plain text")); err == nil {
		t.Error("UTF-16 でないデータを受け入れた")
	}
}

func TestTextLines(t *testing.T) {
	rc := &recipe{
		TextIDs: [][]int{{1}, {2, 3}, {4}, {5}, {6}},
		Voices:  map[string]string{"1": "A10_X", "4": "BA0_X", "5": "BA0_Y"},
	}
	c := kag.NewCtx(&rc.Recipe)
	w := &textWriter{rc: rc}
	lines := []struct {
		text string
		last bool
	}{
		{"「やあ」[l][r]", false},
		{"リマスターでは二つに分かれる行[r]", false},
		{"　駒鳥は鳴いた。[l][r]", false},
		{"『しゃべるッス』[wait time=300][r]", false},
		{"最後。", true},
	}
	for _, l := range lines {
		if err := w.line(c, l.text, l.last); err != nil {
			t.Fatal(err)
		}
	}
	voice := func(code uint32, name string) hcs.Op {
		return hcs.Op{Code: code, Args: []hcs.Arg{hcs.Int(0), hcs.Str(name)}}
	}
	text := func(s string, mode int) hcs.Op { return hcs.Op{Code: hcs.OpText, Text: s, Mode: mode} }
	want := []hcs.Op{
		voice(opVoice, "A10_X"), text("$000001", 1), // [l] = クリック待ち
		text("$000002", 0),                                            // [r] だけで終わる行は次の行へ持ち越す
		voice(opVoiceBacklog, "BA0_X"), text("@x$000003\n$000004", 1), // 地の文に付いた駒鳥のボイス
		voice(opVoice, "BA0_Y"), text("$000005@n", 1), // 『』の台詞は普通のボイス
		{Code: 0x110, Args: []hcs.Arg{hcs.Int(0), hcs.Int(1), hcs.Int(300)}},
		text("\n$000006", 2), // ページ最後
	}
	if !reflect.DeepEqual(c.Ops, want) {
		for n, op := range c.Ops {
			t.Logf("%d: %#x %q %d %+v", n, op.Code, op.Text, op.Mode, op.Args)
		}
		t.Error("命令列が想定と違う")
	}
	if err := w.line(c, "多すぎる行", false); err == nil {
		t.Error("想定より多い本文を受け入れた")
	}
}
