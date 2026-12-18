package cut71b

import (
	"reflect"
	"strings"
	"testing"
)

func TestRowsOf(t *testing.T) {
	for _, c := range []struct {
		text string
		want int
	}{
		{"", 1},
		{"あ", 1},
		{strings.Repeat("あ", pageCols), 1},
		{strings.Repeat("あ", pageCols+1), 2},
		// ルビの指定は本文の文字だけ数える
		{strings.Repeat("あ", pageCols-1) + "<漢|かんじのよみがな>", 1},
	} {
		if got := rowsOf(c.text); got != c.want {
			t.Errorf("rowsOf(%q) = %d, 想定 %d", c.text, got, c.want)
		}
	}
}

func TestPaginate(t *testing.T) {
	long := strings.Repeat("あ", pageCols*3) // 3 行ぶん
	for _, c := range []struct {
		name  string
		lines []string
		want  [][]int
	}{
		{"1 ページに収まる", []string{"あ", "い", "う"}, [][]int{{0, 1, 2}}},
		{"行数で分ける", []string{long, long, "あ"}, [][]int{{0, 1}, {2}}},
		{"台詞の途中では分けない",
			[]string{long, "あ", "「" + long, "　い」", "う"},
			[][]int{{0, 1}, {2, 3, 4}}},
		{"『』の中の「」も 1 つの台詞",
			[]string{long, "あ", "『「い」と", "　言った』"},
			[][]int{{0, 1, 2, 3}}},
		{"1 ページを超える台詞は行で分ける",
			[]string{"あ", "「" + long, long, long + "」", "い"},
			[][]int{{0}, {1}, {2}, {3, 4}}},
		{"閉じ括弧が余っても崩れない", []string{"あ」", "「い", "　う」", "え"}, [][]int{{0, 1, 2, 3}}},
	} {
		if got := paginate(c.lines); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, 想定 %v", c.name, got, c.want)
		}
	}
}

func TestVoiceOp(t *testing.T) {
	for _, c := range []struct {
		voice, line string
		want        uint32
	}{
		{"A30_X_0000", "「台詞」", opVoice},
		{robinVoicePrefix + "X_0000", "『台詞』", opVoice},
		{robinVoicePrefix + "X_0000", "　地の文。", opVoiceBacklog},
	} {
		if got := voiceOp(c.voice, c.line); got != c.want {
			t.Errorf("voiceOp(%q, %q) = %#x, 想定 %#x", c.voice, c.line, got, c.want)
		}
	}
}
