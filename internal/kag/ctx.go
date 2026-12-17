package kag

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/hcs"
)

// 座標の換算。原作は 1024×576、リマスターの配置座標は 480×272 相当の単位。
const (
	scaleX = 0.46875 // 480 / 1024
	scaleY = 0.472   // 立ち絵の縦位置に使われている係数
	// 画面上の窓（切り抜き枠）は 1920×1080 の単位で指定する。
	scaleWindow = 1.875
)

// リマスターの命令番号。
const (
	opVarSet     = 0xe9  // 変数に代入
	opWait       = 0x110 // 時間待ち
	opPage       = 0x12a // ページの開始
	opLineBreak  = 0x142 // 改行
	opBGMPlay    = 0x180
	opBGMStop    = 0x185
	opSEPlay     = 0x190
	opSEStop     = 0x195
	opSEFade     = 0x196
	opSEAct      = 0x197 // 音量・定位を変化させながら再生
	opTransition = 0x200 // 画面の切り替え
	opImgLoad    = 0x240
	opImgFree    = 0x241
	opImgChange  = 0x242 // 同じ位置で画像を差し替え
	opZoom       = 0x246
	opRotate     = 0x247
	opImgHide    = 0x251
	opBlend      = 0x252
	opColor      = 0x253 // 色調補正
	opContrast   = 0x254
	opBrightness = 0x255
	opBlur       = 0x256
	opAnim       = 0x278 // exe 内のアニメーション表を再生
)

// テキストウィンドウの状態を持つ変数。
const (
	varFrameHidden = 1104 // 1 = 枠を隠す
	varWindowType  = 1105 // txtwindowNN の NN
	varWindowExtra = 1106 // 1106..1109 は追加の指定（使わないので 0）
)

var characters = []string{"青子", "有珠", "草十郎"}

// attrs は KAG のタグの属性（名前=値）。
type attrs map[string]string

// Python の \S と同じく、全角空白なども区切りとして扱う。
var attrRe = regexp.MustCompile(`([\p{L}\p{N}_]+)=("[^"]*"|[^\s\x{85}\x{a0}\x{3000}]+)`)

func parseAttrs(line string) attrs {
	a := attrs{}
	for _, m := range attrRe.FindAllStringSubmatch(line, -1) {
		a[m[1]] = m[2]
	}
	return a
}

func (a attrs) has(k string) bool { _, ok := a[k]; return ok }

func (a attrs) or(k, def string) string {
	if v, ok := a[k]; ok {
		return v
	}
	return def
}

func (a attrs) clone() attrs {
	b := make(attrs, len(a))
	for k, v := range a {
		b[k] = v
	}
	return b
}

func parseNum(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v, err == nil
}

// num は属性を数値で返す。無いか数値でなければ ok = false。
func (a attrs) num(k string) (float64, bool) {
	s, ok := a[k]
	if !ok {
		return 0, false
	}
	return parseNum(s)
}

func (a attrs) numOr(k string, def float64) float64 {
	if v, ok := a.num(k); ok {
		return v
	}
	return def
}

// round は Python の round() と同じ「偶数への丸め」。参照実装と結果を揃えるため。
func round(v float64) int { return int(math.RoundToEven(v)) }

// spriteAttr は立ち絵を置いたときの属性と位置。同じ立ち絵の別表情を重ねるときに使う。
type spriteAttr struct {
	a    attrs
	y, x int
}

// Ctx は変換中の状態。
type Ctx struct {
	r     *Recipe
	blurs map[string]bool

	Ops  []hcs.Op
	Warn []string

	// AnimNext は次に使う exe アニメーション番号。原作の fgact / bgact / movepartbg は
	// リマスターでは exe 内の表に焼き込まれていて、スクリプト内の順に番号が並ぶ。
	AnimNext int

	bg        int // 背景が入っているスロット（0 と 1 を交互に使う）
	curBG     string
	freeNext  int
	sprites   *slotMap // 画面にあるもの → スロット
	slotBlur  map[int]int
	slotAttr  map[int]spriteAttr
	pendAdd   []int // 次の画面切り替えで現れるスロット
	pendRm    []int // 次の画面切り替えで消すスロット
	pendBGOld int   // 差し替え前の背景スロット（-1 = なし）
	seCh      int
	seActive  *slotMap // 再生中の効果音 → チャンネル
	frameHide bool
}

func NewCtx(r *Recipe) *Ctx {
	c := &Ctx{r: r, blurs: map[string]bool{}, bg: 1, freeNext: 2, sprites: newSlotMap(),
		slotBlur: map[int]int{}, slotAttr: map[int]spriteAttr{}, pendBGOld: -1, seActive: newSlotMap()}
	for _, n := range r.BlurNames {
		c.blurs[strings.ToLower(n)] = true
	}
	return c
}

func (c *Ctx) emit(code uint32, args ...hcs.Arg) {
	c.Ops = append(c.Ops, hcs.Op{Code: code, Args: args})
}

func (c *Ctx) warnf(format string, v ...any) { c.Warn = append(c.Warn, fmt.Sprintf(format, v...)) }

func i(v int) hcs.Arg { return hcs.Int(v) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// newSlot は空いている画像スロット（2..39）を順に回して選ぶ。
func (c *Ctx) newSlot() (int, error) {
	used := map[int]bool{}
	for _, v := range c.sprites.values() {
		used[v] = true
	}
	for _, v := range c.pendRm {
		used[v] = true
	}
	for n := 0; n < 40; n++ {
		s := c.freeNext
		if c.freeNext >= 39 {
			c.freeNext = 2
		} else {
			c.freeNext++
		}
		if !used[s] {
			return s, nil
		}
	}
	return 0, fmt.Errorf("空きスロットがない")
}

func (c *Ctx) img(name string) string {
	im, _ := find(c.r.Images, name)
	return im
}

func (c *Ctx) sprite(name string) string {
	s, _ := find(c.r.Sprites, name)
	return s[0]
}

// spriteIsFallback は、立ち絵の対応が見た目の照合ではなく代用で決めたものかを返す。
func (c *Ctx) spriteIsFallback(name string) bool {
	s, _ := find(c.r.Sprites, name)
	return strings.Contains(s[1], "fallback")
}

func (c *Ctx) spriteOrImg(name string) string {
	if im := c.sprite(name); im != "" {
		return im
	}
	return c.img(name)
}

var (
	charSpriteRe = regexp.MustCompile(`^(aok|ari|sou)_[a-z]_`)
	blurLevelRe  = regexp.MustCompile(`_(\d\d)_(\d\d)$`)
)

// blurLevels は prefix に "_BB_BB" が付いた登録済みの名前を探し、名前順に返す。
func (c *Ctx) blurLevels(prefix string, rest *regexp.Regexp) (names []string, levels []int) {
	for n := range c.blurs {
		if !strings.HasPrefix(n, prefix) {
			continue
		}
		m := blurLevelRe.FindStringSubmatch(n)
		if m == nil || m[1] != m[2] || !rest.MatchString(n[len(prefix):len(n)-6]) {
			continue
		}
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		lv, _ := strconv.Atoi(n[len(n)-2:])
		levels = append(levels, lv)
	}
	return
}

func nearest(levels []int, b int) int {
	best := levels[0]
	for _, lv := range levels[1:] {
		if abs(lv-b) < abs(best-b) {
			best = lv
		}
	}
	return best
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

var (
	emptyRe = regexp.MustCompile(`^$`)
	faceRe  = regexp.MustCompile(`^_\d\d$`)
)

// fixBlur は、ぼかし付きで表示する画像について、使えるぼかし段階を決める。
// リマスターはぼかし済みの画像 "<名前>_BB_BB" を別に持っていて、無い段階は指定できない。
func (c *Ctx) fixBlur(name, im string, b int) (string, int) {
	if b == 0 || c.blurs[fmt.Sprintf("%s_%02d_%02d", im, b, b)] {
		return im, b
	}
	if !charSpriteRe.MatchString(im) { // 立ち絵以外: 同じ画像の別のぼかし段階から近いものを選ぶ
		b2 := 0
		if _, lv := c.blurLevels(im, emptyRe); len(lv) > 0 {
			b2 = nearest(lv, b)
		}
		c.warnf("ぼかし画像 %s_%02d_%02d が無い → ぼかし %d", im, b, b, b2)
		return im, b2
	}
	base, face := im[:len(im)-3], im[len(im)-2:]
	names, levels := c.blurLevels(base, faceRe)
	var sameB []string
	var sameF []int
	for k, n := range names {
		if levels[k] == b {
			sameB = append(sameB, n)
		}
		if n[len(base)+1:len(base)+3] == face {
			sameF = append(sameF, levels[k])
		}
	}
	im2, b2 := im, 0
	switch {
	case c.spriteIsFallback(name) && len(sameB) > 0:
		im2, b2 = sameB[0][:len(base)+3], b // 表情が代用のときは、ぼかし段階を優先する
	case len(sameF) > 0:
		b2 = nearest(sameF, b)
	}
	c.warnf("ぼかし画像 %s_%02d_%02d が無い → %s ぼかし %d", im, b, b, im2, b2)
	return im2, b2
}

// zOf は原作の index（重なり順）を Z 値に直す。表に無い値は前後から線形補間する。
func (c *Ctx) zOf(a attrs) (int, error) {
	index := 1000
	if s, ok := a["index"]; ok {
		v, err := strconv.Atoi(s)
		if err != nil {
			return 0, fmt.Errorf("index=%s が整数でない", s)
		}
		index = v
	}
	z := map[int]int{}
	var ks []int
	for k, v := range c.r.Tables.Z {
		n, _ := strconv.Atoi(k)
		z[n] = v
		ks = append(ks, n)
	}
	sort.Ints(ks)
	if v, ok := z[index]; ok {
		return v, nil
	}
	lo, hi := ks[0], ks[len(ks)-1]
	for _, k := range ks {
		if k < index {
			lo = k
		}
	}
	for n := len(ks) - 1; n >= 0; n-- {
		if ks[n] > index {
			hi = ks[n]
		}
	}
	if lo == hi {
		return z[lo], nil
	}
	return int(float64(z[lo]) + float64(z[hi]-z[lo])*float64(index-lo)/float64(hi-lo)), nil
}

var (
	monoRe   = regexp.MustCompile(`^mono([0-9a-fA-F]{6})$`)
	fixedEff = map[string][2]int{"nega": {0, 4}, "sepia": {0, 3}, "屋外昼": {0, 40}, "none": {0, 0}, "monocro": {0, 2}}
)

// effect は原作の effect 名を色調補正 [色, 種類] に直す。
func (c *Ctx) effect(e string) ([2]int, bool) {
	if v, ok := find(c.r.Tables.Effect, e); ok {
		return v, true
	}
	if m := monoRe.FindStringSubmatch(e); m != nil {
		v, _ := strconv.ParseInt(m[1], 16, 32)
		return [2]int{int(v), 1}, true
	}
	if v, ok := fixedEff[e]; ok {
		return v, true
	}
	c.warnf("effect %s の対応が無い", e)
	return [2]int{}, false
}

var bgLargeRe = regexp.MustCompile(`^(bg\d\d|im\d\d)l`)

// env は今の背景に合わせて立ち絵にかける色調補正を返す。
func (c *Ctx) env() ([2]int, bool) {
	if c.curBG == "" {
		return [2]int{}, false
	}
	for _, k := range []string{c.curBG, bgLargeRe.ReplaceAllString(c.curBG, "$1")} {
		if v, ok := find(c.r.Tables.Env, k); ok {
			if v == nil {
				return [2]int{}, false
			}
			return *v, true
		}
	}
	return [2]int{}, false
}

func (c *Ctx) emitColor(e [2]int, ok bool, slot int) {
	if ok {
		c.emit(opColor, i(e[0]), i(e[1]), i(slot))
	}
}

// colorFor は effect の指定があればそれを、無ければ背景に合わせた補正をかける。
func (c *Ctx) colorFor(a attrs, slot int) {
	if e, ok := a["effect"]; ok {
		v, ok := c.effect(e)
		c.emitColor(v, ok, slot)
		return
	}
	v, ok := c.env()
	c.emitColor(v, ok, slot)
}

func (c *Ctx) blendFor(a attrs, slot int) {
	if t, ok := c.r.Tables.Type[a["type"]]; ok && a["type"] != "" {
		c.emit(opBlend, hcs.Neg1, i(0), i(t), i(slot))
	}
}

// modifiers は拡大・回転・ぼかしなどの指定を命令にする。change は差し替え（chgfg）のとき。
func (c *Ctx) modifiers(a attrs, slot int, change bool) {
	zx, okx := a.num("zoomx")
	zy, oky := a.num("zoomy")
	if z, ok := a.num("zoom"); ok {
		if !okx {
			zx, okx = z, true
		}
		if !oky {
			zy, oky = z, true
		}
	}
	if okx || oky {
		f := func(v float64, ok bool) hcs.Arg {
			if !ok {
				return hcs.U
			}
			return i(round(v * 10))
		}
		first := i(0)
		if change {
			first = hcs.U
		}
		c.emit(opZoom, first, i(0), i(0), f(zy, oky), f(zx, okx), f(zy, oky), f(zx, okx), i(slot))
	}
	if r, _ := a.num("rotate"); r != 0 {
		rv := -round(r * 100)
		c.emit(opRotate, i(0), i(0), i(0), i(0), i(rv), i(rv), i(slot))
	}
	if b, ok := a.num("blur"); b != 0 || (change && ok) {
		c.emit(opBlur, i(int(b)), i(int(b)), i(slot))
	}
	if v, _ := a.num("contrast"); v != 0 {
		c.emit(opContrast, i(int(v)), i(slot))
	}
	if v, _ := a.num("brightness"); v != 0 {
		c.emit(opBrightness, i(int(v)), i(slot))
	}
}

// key は画面上のものを見分ける名前。id 指定 > キャラクター（1 人 1 枚）> 画像名。
func (c *Ctx) key(a attrs, name string) string {
	if id, ok := a["id"]; ok {
		return "id:" + id
	}
	for _, ch := range characters {
		if strings.HasPrefix(name, ch) {
			return "ch:" + ch
		}
	}
	return "nm:" + name
}

func isCharacter(name string) bool {
	for _, ch := range characters {
		if strings.HasPrefix(name, ch) {
			return true
		}
	}
	return false
}

// removeAll は画面上のものを全部、次の切り替えで消す対象にする。
func (c *Ctx) removeAll() {
	c.pendRm = append(c.pendRm, c.sprites.values()...)
	c.sprites.clear()
}

func (c *Ctx) remove(key string) {
	if s, ok := c.sprites.pop(key); ok {
		c.pendRm = append(c.pendRm, s)
	}
}

// textOff は textoff=0（切り替え中も本文を消さない）の指定があるかを返す。
func textOff(a attrs) bool { return a["textoff"] == "0" }

// Flush は溜めておいた画像の出し入れを、画面の切り替えとして確定する。
func (c *Ctx) Flush(time float64, keepText bool) {
	if len(c.pendAdd) == 0 && len(c.pendRm) == 0 && c.pendBGOld < 0 {
		return
	}
	for _, s := range c.pendRm {
		c.emit(opImgHide, i(0), i(s))
	}
	tf := hcs.Neg1
	if keepText {
		tf = i(0)
	}
	c.emit(opTransition, i(0), i(256), tf, i(0), i(int(time)), i(0))
	dels := append([]int(nil), c.pendRm...)
	if c.pendBGOld >= 0 {
		dels = append(dels, c.pendBGOld)
	}
	for _, s := range dels {
		c.emit(opImgFree, i(s))
	}
	if len(dels) > 0 {
		c.emit(opTransition, i(0), i(256), i(0), i(0), i(0), i(1))
	}
	c.pendAdd, c.pendRm, c.pendBGOld = nil, nil, -1
}

// flushIfTimed は time か rule の指定があるタグで、その場で切り替えを確定する。
func (c *Ctx) flushIfTimed(a attrs) {
	if a.has("time") || a.has("rule") {
		c.Flush(a.numOr("time", 0), textOff(a))
	}
}

// SetVar は変数に値を代入する。
func (c *Ctx) SetVar(v, val int) { c.emit(opVarSet, i(val), hcs.Str("eq"), i(v), i(0)) }

// StopAllSE は再生中の効果音を全部フェードアウトで止める。
func (c *Ctx) StopAllSE(time int) {
	for _, ch := range c.seActive.values() {
		c.emit(opSEStop, i(0), i(time), i(0), i(ch))
	}
}

// ResetWindow はテキストウィンドウを「枠あり・種類 kind」の状態にする。
func (c *Ctx) ResetWindow(kind int) {
	c.SetVar(varFrameHidden, 0)
	c.setWindow(kind)
}

func (c *Ctx) setWindow(kind int) {
	c.SetVar(varWindowType, kind)
	for v := varWindowExtra; v < varWindowExtra+4; v++ {
		c.SetVar(v, 0)
	}
}
