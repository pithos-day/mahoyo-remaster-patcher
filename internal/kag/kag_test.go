package kag

import (
	"reflect"
	"testing"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/hcs"
)

func TestParseAttrs(t *testing.T) {
	got := parseAttrs(`@fg storage=有珠制服04a(近)|h center=51 vcenter=-102 zoomx=-200 rule="cross fade" id=pb1　全角空白の後ろ`)
	want := attrs{"storage": "有珠制服04a(近)|h", "center": "51", "vcenter": "-102", "zoomx": "-200",
		"rule": `"cross fade"`, "id": "pb1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
	if v, ok := got.num("vcenter"); !ok || v != -102 {
		t.Errorf("num(vcenter) = %v, %v", v, ok)
	}
	if _, ok := got.num("storage"); ok {
		t.Error("数値でない属性を数値として読めた")
	}
	if got.numOr("none", 7) != 7 || got.or("none", "x") != "x" || got.has("none") {
		t.Error("無い属性の既定値が違う")
	}
}

func TestSplitKeys(t *testing.T) {
	cases := map[string][][]string{
		"(0,play,se01,100)(500,play,se02,200)": {{"0", "play", "se01", "100"}, {"500", "play", "se02", "200"}},
		"(0,a)(-5,b)":                          {{"0", "a"}, {"-5", "b"}},
		// 値の中の「)(」は、後ろが数字でなければ区切りではない
		"(0,x,(a)(b))(10,y)": {{"0", "x", "(a)(b)"}, {"10", "y"}},
		"(0,only)":           {{"0", "only"}},
		`"(0,quoted)"`:       nil,
		"":                   nil,
	}
	for in, want := range cases {
		if got := splitKeys(in); !reflect.DeepEqual(got, want) {
			t.Errorf("splitKeys(%q) = %v, 想定 %v", in, got, want)
		}
	}
}

func TestRoundHalfToEven(t *testing.T) {
	for in, want := range map[float64]int{0.5: 0, 1.5: 2, 2.5: 2, -0.5: 0, -1.5: -2, 2.4: 2, 2.6: 3} {
		if got := round(in); got != want {
			t.Errorf("round(%v) = %d, 想定 %d", in, got, want)
		}
	}
}

func TestSlotMapKeepsInsertionOrder(t *testing.T) {
	m := newSlotMap()
	m.set("a", 1)
	m.set("b", 2)
	m.set("c", 3)
	m.set("a", 9) // 既にあるキーは位置を変えない
	if got := m.values(); !reflect.DeepEqual(got, []int{9, 2, 3}) {
		t.Errorf("%v", got)
	}
	if v, ok := m.pop("b"); !ok || v != 2 {
		t.Errorf("pop(b) = %d, %v", v, ok)
	}
	m.set("b", 5) // 消してから入れ直すと末尾
	if got := m.values(); !reflect.DeepEqual(got, []int{9, 3, 5}) {
		t.Errorf("%v", got)
	}
	if _, ok := m.pop("zzz"); ok {
		t.Error("無いキーを pop できた")
	}
}

// keyed はテスト用に、名前で書いた表のキーを Key で直す。
func keyed[V any](m map[string]V) map[string]V {
	out := make(map[string]V, len(m))
	for k, v := range m {
		out[Key(k)] = v
	}
	return out
}

func testRecipe() *Recipe {
	return &Recipe{
		Images:    keyed(map[string]string{"bgA": "img0001", "black": "img0408"}),
		Sprites:   keyed(map[string][2]string{"青子A": {"aok_n_01_01_00", "test"}, "青子A|b": {"aok_n_01_01_02", "test"}}),
		Dims:      map[string][4]int{},
		BlurNames: []string{"aok_n_01_01_00_03_03", "img0001_02_02", "img0001_06_06"},
		Tables: Tables{
			BGM:    keyed(map[string]int{"m01": 2}),
			Effect: keyed(map[string][2]int{"夕": {0, 12}}),
			Env:    keyed(map[string]*[2]int{"bgA": nil}),
			Type:   map[string]int{"13": 0},
			Z:      map[string]int{"1000": 450, "2000": 650},
		},
	}
}

func TestKey(t *testing.T) {
	if Key("bgA") == Key("bgB") || len(Key("bgA")) != 16 || Key("bgA") != Key("bgA") {
		t.Error("Key が名前ごとに決まった 16 桁になっていない")
	}
}

func TestZOf(t *testing.T) {
	c := NewCtx(testRecipe())
	for index, want := range map[string]int{"1000": 450, "2000": 650, "1500": 550, "1250": 500, "500": 450, "3000": 650} {
		if got, err := c.zOf(attrs{"index": index}); err != nil || got != want {
			t.Errorf("zOf(%s) = %d, %v; 想定 %d", index, got, err, want)
		}
	}
	if got, _ := c.zOf(attrs{}); got != 450 {
		t.Errorf("index 省略時 = %d", got)
	}
	if _, err := c.zOf(attrs{"index": "abc"}); err == nil {
		t.Error("整数でない index を受け入れた")
	}
}

func TestNewSlotSkipsUsed(t *testing.T) {
	c := NewCtx(testRecipe())
	c.sprites.set("x", 3)
	c.pendRm = []int{4}
	var got []int
	for n := 0; n < 3; n++ {
		s, err := c.newSlot()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	if !reflect.DeepEqual(got, []int{2, 5, 6}) {
		t.Errorf("%v", got)
	}
	c.freeNext = 39 // 39 の次は 2 に戻る
	a, _ := c.newSlot()
	b, _ := c.newSlot()
	if a != 39 || b != 2 {
		t.Errorf("%d, %d", a, b)
	}
}

func TestFixBlur(t *testing.T) {
	c := NewCtx(testRecipe())
	cases := []struct {
		name, im string
		b        int
		wantIm   string
		wantB    int
	}{
		{"ぼかし無し", "aok_n_01_01_00", 0, "aok_n_01_01_00", 0},
		{"登録済みの段階", "aok_n_01_01_00", 3, "aok_n_01_01_00", 3},
		{"立ち絵: 同じ表情の近い段階", "aok_n_01_01_00", 5, "aok_n_01_01_00", 3},
		{"立ち絵: ぼかし画像が無い表情", "aok_n_01_01_02", 3, "aok_n_01_01_02", 0},
		{"画像: 近い段階", "img0001", 3, "img0001", 2},
		{"画像: 近い段階（上）", "img0001", 5, "img0001", 6},
		{"画像: ぼかし画像が無い", "img0408", 3, "img0408", 0},
	}
	for _, k := range cases {
		if im, b := c.fixBlur("青子A", k.im, k.b); im != k.wantIm || b != k.wantB {
			t.Errorf("%s: %s, %d", k.name, im, b)
		}
	}
}

func codes(ops []hcs.Op) []uint32 {
	out := make([]uint32, len(ops))
	for n, op := range ops {
		out[n] = op.Code
	}
	return out
}

func ints(v ...int) []hcs.Arg {
	out := make([]hcs.Arg, len(v))
	for n, x := range v {
		out[n] = hcs.Int(x)
	}
	return out
}

const scene = `@call target=*tladata
@iscript
ここは本文ではない
@endscript
*page0|
@bg storage=bgA time=500 rule=crossfade
@fg storage=青子A center=512 vcenter=288 index=1000
@trans time=300
;コメントは読み飛ばす
こんにちは[l][r]
@chgfg storage=青子A|b time=200
@wact
@nosuchtag
@clall
@pg
*tladata
@fg storage=青子A
`

func TestTranslate(t *testing.T) {
	c := NewCtx(testRecipe())
	var texts []string
	var lasts []bool
	err := Translate(scene, c, func(c *Ctx, line string, last bool) error {
		texts, lasts = append(texts, line), append(lasts, last)
		c.Text("$000001", 2)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	c.Flush(0, true)
	if !reflect.DeepEqual(texts, []string{"こんにちは[l][r]"}) || !reflect.DeepEqual(lasts, []bool{true}) {
		t.Errorf("本文 = %q, last = %v", texts, lasts)
	}
	want := []uint32{
		opPage,
		opImgHide, opImgLoad, opRotate, opTransition, opImgFree, opTransition, // 背景: 読み込み → 切り替え → 古い背景を解放
		opImgLoad,    // 立ち絵（まだ出さない）
		opTransition, // @trans で出す
		hcs.OpText,
		opImgChange, opImgHide, opTransition, opImgFree, opTransition, // 表情の差し替え
		opImgHide, opTransition, opImgFree, opTransition, // @clall の分を最後の Flush で消す
	}
	if got := codes(c.Ops); !reflect.DeepEqual(got, want) {
		t.Fatalf("命令の並び = %#x", got)
	}
	u, cc := hcs.U, hcs.Str("CC")
	check := func(n int, wantArgs []hcs.Arg) {
		t.Helper()
		if !reflect.DeepEqual(c.Ops[n].Args, wantArgs) {
			t.Errorf("命令 %d (%#x) の引数 = %+v", n, c.Ops[n].Code, c.Ops[n].Args)
		}
	}
	// 背景はスロット 0 へ。位置は「基準値 + ずれ」の式
	check(2, append(append(ints(0, 0, 0, 0, 0, 0), hcs.Neg1, hcs.Int(0), hcs.Int(0), cc), append(ints(0, 2, 255, 1000),
		hcs.Expr(hcs.OpAdd, hcs.Int(136), hcs.Int(0)), hcs.Expr(hcs.OpAdd, hcs.Int(240), hcs.Int(0)), hcs.Str("img0001"), hcs.Int(0))...))
	check(4, []hcs.Arg{hcs.Int(0), hcs.Int(256), hcs.Neg1, hcs.Int(0), hcs.Int(500), hcs.Int(0)})
	check(5, ints(1)) // 古い背景のスロット
	// 立ち絵はスロット 2 へ。座標は 1024×576 から換算、Z は index から
	check(7, append(append(ints(0, 0, 0, 0, 0, 0), hcs.Neg1, hcs.Int(0), hcs.Int(0), cc), append(ints(0, 450, 255, 1000, 135, 240),
		hcs.Str("aok_n_01_01_00"), hcs.Int(2))...))
	// 差し替えは位置を指定しない（元の位置のまま）
	check(10, []hcs.Arg{hcs.Int(2), u, u, u, u, u, u, u, u, u, cc, u, u, u, u, u, u, hcs.Str("aok_n_01_01_02"), hcs.Int(3)})
	// textoff=0 の指定が無い切り替えは、切り替え中に本文を消す（3 番目の引数が -1）
	check(12, []hcs.Arg{hcs.Int(0), hcs.Int(256), hcs.Neg1, hcs.Int(0), hcs.Int(200), hcs.Int(0)})
	if len(c.Warn) != 2 {
		t.Errorf("警告は @wact と @nosuchtag の 2 件のはず: %v", c.Warn)
	}
}

func TestSoundTags(t *testing.T) {
	c := NewCtx(testRecipe())
	src := `@se storage=se01 volume=35 pan=40 loop=1
@se storage=se02
@fadese storage=se01 time=4000 volume=30
@seact keys=(0,play,se03,1000,80,,0,-100,20,100)
@sestop storage=se01 time=300
@play storage=m01 time=1000
@play storage=unknown
@playstop time=2000
@sestop
`
	if err := Translate(src, c, nil); err != nil {
		t.Fatal(err)
	}
	want := []hcs.Op{
		{Code: opSEPlay, Args: append(ints(0, 0, 89, 35), hcs.Str("SE01"), hcs.Int(1), hcs.Int(0))},
		{Code: opSEPlay, Args: append(ints(0, 0, 64, 100), hcs.Str("SE02"), hcs.Int(0), hcs.Int(1))},
		{Code: opSEFade, Args: ints(0, 4000, 30, 0, 0, 0)},
		{Code: opSEAct, Args: append(ints(0, 1000, 0, 128, 80, 20, 0), hcs.Str("SE03"), hcs.Int(2))},
		{Code: opSEStop, Args: ints(0, 300, 0, 0)},
		{Code: opBGMPlay, Args: ints(0, 1000, 1, 100, 2)},
		{Code: opBGMStop, Args: ints(0, 2000, 0)},
		{Code: opSEStop, Args: ints(0, 0, 0, 1)}, // 残っている se02, se03 を再生した順に止める
		{Code: opSEStop, Args: ints(0, 0, 0, 2)},
	}
	if !reflect.DeepEqual(c.Ops, want) {
		for n, op := range c.Ops {
			t.Logf("%d: %#x %+v", n, op.Code, op.Args)
		}
		t.Error("命令列が想定と違う")
	}
	if len(c.Warn) != 1 {
		t.Errorf("警告は未知の BGM の 1 件のはず: %v", c.Warn)
	}
}

func TestWindowTags(t *testing.T) {
	c := NewCtx(testRecipe())
	src := "@invisibleframe\n@position frame=txtwindow02\n@position frame=txtwindow01\n@position frame=other\n"
	if err := Translate(src, c, nil); err != nil {
		t.Fatal(err)
	}
	set := func(v, val int) hcs.Op {
		return hcs.Op{Code: opVarSet, Args: []hcs.Arg{hcs.Int(val), hcs.Str("eq"), hcs.Int(v), hcs.Int(0)}}
	}
	want := []hcs.Op{
		set(1104, 1),
		// 枠を隠したあとの position は、枠を再び見せる
		set(1104, 0), set(1105, 2), set(1106, 0), set(1107, 0), set(1108, 0), set(1109, 0),
		set(1105, 1), set(1106, 0), set(1107, 0), set(1108, 0), set(1109, 0),
	}
	if !reflect.DeepEqual(c.Ops, want) {
		t.Errorf("%+v", c.Ops)
	}
	if len(c.Warn) != 1 {
		t.Errorf("警告は frame=other の 1 件のはず: %v", c.Warn)
	}
}
