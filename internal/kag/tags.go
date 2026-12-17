package kag

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/hcs"
)

// 対応する画像が無い背景の代わりに使う黒画像。
const blackImage = "img0408"

// 原作の標準の背景サイズと、その基準位置。
var defaultDims = [4]int{136, 240, 1024, 576}

type tagFunc func(c *Ctx, a attrs) error

var tags map[string]tagFunc

func init() {
	tags = map[string]tagFunc{
		"bg": (*Ctx).tagBG, "fg": (*Ctx).tagFG, "chgfg": (*Ctx).tagChgFG, "clfg": (*Ctx).tagClFG,
		"clall": (*Ctx).tagClAll, "partbg": (*Ctx).tagPartBG, "movepartbg": (*Ctx).tagMovePartBG,
		"fgact": func(c *Ctx, a attrs) error { return c.act(a, false) },
		"bgact": func(c *Ctx, a attrs) error { return c.act(a, true) },
		"trans": (*Ctx).tagTrans, "wait": (*Ctx).tagWait,
		"se": (*Ctx).tagSE, "sestop": (*Ctx).tagSEStop, "fadese": (*Ctx).tagFadeSE, "seact": (*Ctx).tagSEAct,
		"play": (*Ctx).tagPlay, "playstop": (*Ctx).tagPlayStop,
		"invisibleframe": (*Ctx).tagInvisibleFrame, "visibleframe": (*Ctx).tagVisibleFrame,
		"position": (*Ctx).tagPosition,
		// リマスターは stopaction に当たる命令を出さない
		"stopaction": func(*Ctx, attrs) error { return nil },
	}
}

// 変換しなくてよいタグ（スクリプトの制御で、画面には出ない）。
var controlTags = map[string]bool{"call": true, "return": true, "eval": true, "l": true}

// 未対応の演出タグ。読み飛ばして警告を出す。
var unsupportedTags = map[string]bool{"wact": true, "partbgact": true, "movefg": true}

// offsetExpr は「基準値 ± ずれ」を式の引数にする。
func offsetExpr(base, off int) hcs.Arg {
	if off >= 0 {
		return hcs.Expr(hcs.OpAdd, i(base), i(off))
	}
	return hcs.Expr(hcs.OpSub, i(base), i(-off))
}

// windowArg は窓の座標を引数にする（負の値は 0 - n の式）。
func windowArg(v float64) hcs.Arg {
	if v >= 0 {
		return i(round(v))
	}
	return hcs.Expr(hcs.OpSub, i(0), i(round(-v)))
}

func (c *Ctx) tagBG(a attrs) error {
	name := a["storage"]
	im := c.img(name)
	if im == "" {
		c.warnf("背景 %s の対応が無い", name)
		im = blackImage
	}
	old, slot := c.bg, 1-c.bg
	if c.pendBGOld >= 0 { // 切り替え前に背景を 2 回替えたときは同じスロットを使い回す
		slot = c.bg
	}
	c.emit(opImgHide, i(1), i(old))
	d, ok := find(c.r.Dims, name)
	if !ok {
		d = defaultDims
	}
	left := a.numOr("left", float64(1024-d[2])/2)
	top := a.numOr("top", float64(576-d[3])/2)
	b := int(a.numOr("blur", 0))
	c.emit(opImgLoad, i(0), i(0), i(0), i(0), i(0), i(0), hcs.Neg1, i(b), i(b), hcs.Str("CC"), i(0), i(2), i(255), i(1000),
		offsetExpr(d[0], round(top*scaleX)), offsetExpr(d[1], round(left*scaleX)), hcs.Str(im), i(slot))
	r, _ := a.num("rotate")
	rv := -round(r * 100)
	c.emit(opRotate, i(0), i(0), i(0), i(0), i(rv), i(rv), i(slot))
	rest := a.clone()
	delete(rest, "rotate")
	c.modifiers(rest, slot, false)
	if e, ok := a["effect"]; ok {
		v, ok := c.effect(e)
		c.emitColor(v, ok, slot)
	}
	c.bg, c.pendBGOld, c.curBG = slot, old, name
	if a.or("noclear", "0") != "1" {
		c.removeAll()
	}
	c.flushIfTimed(a)
	return nil
}

func (c *Ctx) tagFG(a attrs) error {
	name := a["storage"]
	var im string
	if name == "black" || name == "white" {
		im = c.img(name)
	} else {
		im = c.spriteOrImg(name)
	}
	if im == "" {
		c.warnf("前景 %s の対応が無い", name)
		return nil
	}
	key := c.key(a, name)
	c.remove(key)
	slot, err := c.newSlot()
	if err != nil {
		return err
	}
	y, x := int(a.numOr("vcenter", 288)*scaleY), int(a.numOr("center", 512)*scaleX)
	b, opacity := int(a.numOr("blur", 0)), int(a.numOr("opacity", 255))
	im, b = c.fixBlur(name, im, b)
	a = a.clone()
	a["blur"] = strconv.Itoa(b)
	c.slotBlur[slot] = b
	z, err := c.zOf(a)
	if err != nil {
		return err
	}
	c.emit(opImgLoad, i(0), i(0), i(0), i(0), i(0), i(0), hcs.Neg1, i(b), i(b), hcs.Str("CC"), i(0), i(z), i(opacity), i(1000),
		i(y), i(x), hcs.Str(im), i(slot))
	c.colorFor(a, slot)
	c.blendFor(a, slot)
	c.modifiers(a, slot, false)
	c.sprites.set(key, slot)
	c.pendAdd = append(c.pendAdd, slot)
	c.slotAttr[slot] = spriteAttr{a, y, x}
	c.flushIfTimed(a)
	return nil
}

func (c *Ctx) tagChgFG(a attrs) error {
	name := a["storage"]
	im := c.spriteOrImg(name)
	key := c.key(a, name)
	old, ok := c.sprites.get(key)
	if !ok || im == "" {
		c.warnf("chgfg %s: 差し替える相手が無い", name)
		return nil
	}
	slot, err := c.newSlot()
	if err != nil {
		return err
	}
	want := int(a.numOr("blur", float64(c.slotBlur[old])))
	im, b := c.fixBlur(name, im, want)
	if b != want || a.has("blur") {
		a = a.clone()
		a["blur"] = strconv.Itoa(b)
	}
	c.slotBlur[slot] = b
	// 位置の指定が無ければ元の位置のまま
	pos := func(k string, scale float64) (hcs.Arg, int, bool) {
		v, ok := a.num(k)
		if !ok {
			return hcs.U, 0, false
		}
		return i(int(v * scale)), int(v * scale), true
	}
	ya, y, hasY := pos("vcenter", scaleY)
	xa, x, hasX := pos("center", scaleX)
	u := hcs.U
	c.emit(opImgChange, i(old), u, u, u, u, u, u, u, u, u, hcs.Str("CC"), u, u, u, u, ya, xa, hcs.Str(im), i(slot))
	c.modifiers(a, slot, true)
	if e, ok := a["effect"]; ok {
		v, ok := c.effect(e)
		c.emitColor(v, ok, slot)
	}
	c.sprites.set(key, slot)
	c.pendRm = append(c.pendRm, old)
	c.pendAdd = append(c.pendAdd, slot)
	if prev, ok := c.slotAttr[old]; ok {
		merged := prev.a.clone()
		for k, v := range a {
			merged[k] = v
		}
		if !hasY {
			y = prev.y
		}
		if !hasX {
			x = prev.x
		}
		c.slotAttr[slot] = spriteAttr{merged, y, x}
	}
	c.Flush(a.numOr("time", 0), textOff(a))
	return nil
}

func (c *Ctx) tagClFG(a attrs) error {
	if name := a["storage"]; name != "" {
		c.remove(c.key(a, name))
	} else {
		c.removeAll()
	}
	if a.has("time") {
		c.Flush(a.numOr("time", 0), textOff(a))
	}
	return nil
}

func (c *Ctx) tagClAll(attrs) error { c.removeAll(); return nil }

// ClearAll は画面上のものを全部消す対象にする（シーンの終わりに使う）。
func (c *Ctx) ClearAll() { c.removeAll() }

// 画面の一部に別の画像を出す「窓」。枠の太さの既定値は 40。
func (c *Ctx) tagPartBG(a attrs) error {
	if bg, ok := a["bgstorage"]; ok {
		if err := c.tagBG(attrs{"storage": bg, "noclear": a.or("noclear", "1")}); err != nil {
			return err
		}
	} else if a.or("noclear", "1") != "1" {
		c.removeAll()
	}
	name := a["storage"]
	if c.sprite(name) != "" && isCharacter(name) {
		return c.faceOverlay(a, name)
	}
	im := c.spriteOrImg(name)
	d, ok := find(c.r.Dims, strings.SplitN(name, "|", 2)[0])
	if !ok {
		d, ok = find(c.r.Dims, name)
	}
	if im == "" || !ok {
		c.warnf("partbg %s の対応が無い", name)
		return nil
	}
	w, h := float64(d[2]), float64(d[3])
	key := "pb:" + a.or("id", "pb1")
	c.remove(key)
	slot, err := c.newSlot()
	if err != nil {
		return err
	}
	W, H := a.numOr("width", 1024), a.numOr("height", 576)
	cx, cy := a.numOr("center", 512), a.numOr("vcenter", 288)
	x := int((cx - W/2 + w/2 - a.numOr("srcleft", 0)) * scaleX)
	y := int((cy - H/2 + h/2 - a.numOr("srctop", 0)) * scaleX)
	border := boolInt(a["bordercolor"] != "none")
	b := int(a.numOr("blur", 0))
	opacity := int(a.numOr("opacity", 255))
	if opacity == 0 {
		opacity = 255
	}
	im, b = c.fixBlur(name, im, b)
	a = a.clone()
	a["blur"] = strconv.Itoa(b)
	c.slotBlur[slot] = b
	z, err := c.zOf(a)
	if err != nil {
		return err
	}
	c.emit(opImgLoad, i(border), windowArg(a.numOr("bordersize", 40)*scaleWindow), windowArg(H*scaleWindow), windowArg(W*scaleWindow),
		windowArg((cy-H/2)*scaleWindow), windowArg((cx-W/2)*scaleWindow),
		hcs.Neg1, i(b), i(b), hcs.Str("CC"), i(0), i(z), i(opacity), i(1000), i(y), i(x), hcs.Str(im), i(slot))
	c.colorFor(a, slot)
	c.blendFor(a, slot)
	// 窓の中身の拡大・回転は src* で指定する
	m := attrs{}
	for dst, src := range map[string]string{"zoom": "srczoom", "zoomx": "srczoomx", "zoomy": "srczoomy", "rotate": "srcrotate",
		"blur": "blur", "contrast": "contrast", "brightness": "brightness"} {
		if v, ok := a[src]; ok {
			m[dst] = v
		}
	}
	c.modifiers(m, slot, false)
	c.sprites.set(key, slot)
	c.pendAdd = append(c.pendAdd, slot)
	c.flushIfTimed(a)
	return nil
}

// faceOverlay は「同じ立ち絵の別表情」を小さな窓で重ねる partbg（ウインクなど）を変換する。
// リマスターは別表情の立ち絵を元の立ち絵と同じ位置に置き、画面上の窓で切り抜いている。
func (c *Ctx) faceOverlay(a attrs, name string) error {
	main, ok := c.sprites.get(c.key(attrs{}, name))
	ma, ok2 := c.slotAttr[main]
	if !ok || !ok2 {
		c.warnf("partbg %s: 重ねる相手の立ち絵が無い", name)
		return nil
	}
	b := int(a.numOr("blur", ma.a.numOr("blur", 0)))
	im, b := c.fixBlur(name, c.sprite(name), b)
	key := "pb:" + a.or("id", "pb1")
	c.remove(key)
	slot, err := c.newSlot()
	if err != nil {
		return err
	}
	W, H := a.numOr("width", 1024), a.numOr("height", 576)
	cx, cy := a.numOr("center", 512), a.numOr("vcenter", 288)
	opacity := int(a.numOr("opacity", ma.a.numOr("opacity", 255)))
	z, err := c.zOf(a)
	if err != nil {
		return err
	}
	c.emit(opImgLoad, i(0), windowArg(a.numOr("bordersize", 40)*scaleWindow), windowArg(H*scaleWindow), windowArg(W*scaleWindow),
		windowArg((cy-H/2)*scaleWindow), windowArg((cx-W/2)*scaleWindow),
		hcs.Neg1, i(b), i(b), hcs.Str("CC"), i(0), i(z), i(opacity), i(1000), i(ma.y), i(ma.x), hcs.Str(im), i(slot))
	// 色調補正・合成・拡大などは元の立ち絵に合わせる
	switch {
	case a.has("effect"):
		c.colorFor(a, slot)
	default:
		c.colorFor(ma.a, slot)
	}
	c.blendFor(ma.a, slot)
	m := attrs{}
	for _, k := range []string{"zoom", "zoomx", "zoomy", "rotate", "contrast", "brightness"} {
		if v, ok := ma.a[k]; ok {
			m[k] = v
		}
	}
	c.modifiers(m, slot, false)
	c.sprites.set(key, slot)
	c.pendAdd = append(c.pendAdd, slot)
	c.flushIfTimed(a)
	return nil
}

// splitKeys は keys=(...)(...) を 1 組ずつに分ける。区切りは「)(」の直後が数字のところ。
func splitKeys(keys string) [][]string {
	keys = strings.TrimSpace(keys)
	if !strings.HasPrefix(keys, "(") {
		return nil
	}
	body := keys[1 : len(keys)-1]
	var rows [][]string
	start := 0
	for p := 0; p+2 < len(body); p++ {
		if body[p] != ')' || body[p+1] != '(' {
			continue
		}
		q := p + 2
		if body[q] == '-' {
			q++
		}
		if q < len(body) && body[q] >= '0' && body[q] <= '9' {
			rows = append(rows, strings.Split(body[start:p], ","))
			start = p + 2
		}
	}
	return append(rows, strings.Split(body[start:], ","))
}

// act は fgact / bgact（画像を動かすアニメーション）を変換する。
// 動きそのものは exe 内の表にあるので、番号を指定して再生するだけでよい。
func (c *Ctx) act(a attrs, isBG bool) error {
	id := c.AnimNext
	c.AnimNext++
	if isBG {
		c.anim(id, c.bg, a)
		return nil
	}
	// 最初のキーフレームの値（props の並びに対応。先頭 3 個は時刻など）
	k0 := attrs{}
	if rows := splitKeys(a["keys"]); len(rows) > 0 {
		props := strings.Split(a["props"], ",")
		for n, v := range rows[0] {
			if n >= 3 && n-3 < len(props) {
				k0[strings.TrimLeft(props[n-3], "-")] = v
			}
		}
	}
	name := a["storage"]
	if name == "" {
		name = k0["storage"]
	}
	var key string
	switch {
	case name != "":
		key = c.key(a, name)
	case a.has("id"):
		key = "id:" + a["id"]
	default:
		return fmt.Errorf("fgact: storage も id も無い")
	}
	if _, ok := c.sprites.get(key); !ok {
		// まだ画面に無い画像は、最初のキーフレームの値で置いてから動かす
		fa := attrs{"storage": name}
		set := func(dst, src string) {
			if v := k0[src]; v != "" && v != "~" {
				fa[dst] = v
			}
		}
		for _, n := range []string{"center", "vcenter", "opacity", "zoomx", "zoomy", "rotate", "effect", "type"} {
			set(n, n)
		}
		set("index", "absolute")
		set("blur", "xblur")
		if a.has("id") {
			fa["id"] = a["id"]
		}
		if err := c.tagFG(fa); err != nil {
			return err
		}
		if _, ok := c.sprites.get(key); ok && a.or("page", "fore") != "back" {
			c.Flush(0, textOff(a))
		}
	}
	slot, ok := c.sprites.get(key)
	if !ok {
		c.warnf("fgact %s: 動かす相手が無い", name)
		return nil
	}
	c.anim(id, slot, a)
	return nil
}

func (c *Ctx) anim(id, slot int, a attrs) {
	flag := hcs.Neg1
	if textOff(a) {
		flag = i(0)
	}
	c.emit(opAnim, i(0), i(0), flag, i(id), i(slot))
}

func (c *Ctx) tagMovePartBG(a attrs) error {
	id := c.AnimNext
	c.AnimNext++
	slot, ok := c.sprites.get("pb:" + a.or("id", "pb1"))
	if !ok {
		c.warnf("movepartbg: 動かす窓が無い")
		return nil
	}
	c.anim(id, slot, a)
	return nil
}

func (c *Ctx) tagTrans(a attrs) error {
	c.Flush(a.numOr("time", 0), textOff(a))
	return nil
}

func (c *Ctx) tagWait(a attrs) error {
	c.Flush(0, true)
	c.Wait(int(a.numOr("time", 0)))
	return nil
}

// Wait は時間待ち（ミリ秒）を出す。
func (c *Ctx) Wait(ms int) { c.emit(opWait, i(0), i(1), i(ms)) }

// 効果音のチャンネルは 20 本を順に使う。
func (c *Ctx) nextSEChannel() int {
	ch := c.seCh
	c.seCh = (c.seCh + 1) % 20
	return ch
}

// 定位は原作が -100..100、リマスターが 0..128（中央 64）。
func (c *Ctx) tagSE(a attrs) error {
	ch := c.nextSEChannel()
	pan := int(64 + a.numOr("pan", 0)*0.64)
	c.emit(opSEPlay, i(0), i(int(a.numOr("time", 0))), i(pan), i(int(a.numOr("volume", 100))),
		hcs.Str(strings.ToUpper(a["storage"])), i(boolInt(a["loop"] == "1")), i(ch))
	c.seActive.set(a["storage"], ch)
	return nil
}

func (c *Ctx) tagSEStop(a attrs) error {
	t := int(a.numOr("time", 0))
	var chs []int
	if st, ok := a["storage"]; ok && st != "" {
		if ch, ok := c.seActive.pop(st); ok {
			chs = []int{ch}
		}
	} else {
		chs = c.seActive.values()
		c.seActive.clear()
	}
	for _, ch := range chs {
		c.emit(opSEStop, i(0), i(t), i(0), i(ch))
	}
	return nil
}

func (c *Ctx) tagFadeSE(a attrs) error {
	if ch, ok := c.seActive.get(a["storage"]); ok {
		c.emit(opSEFade, i(0), i(int(a.numOr("time", 0))), i(int(a.numOr("volume", 100))), i(0), i(0), i(ch))
	}
	return nil
}

// seact の keys は (遅延,play,音名,時間,開始音量,,ループ,開始定位,終了音量,終了定位) の並び。
func (c *Ctx) tagSEAct(a attrs) error {
	for _, row := range splitKeys(a["keys"]) {
		f := append(row, make([]string, 10)...)
		if f[1] != "play" {
			c.warnf("seact %s は未対応", strings.Join(row, ","))
			continue
		}
		numOr := func(s string, def float64) float64 {
			if v, ok := parseNum(s); ok {
				return v
			}
			return def
		}
		pan := func(s string) int { return round(64 + numOr(s, 0)*0.64) }
		vol0 := int(numOr(f[4], 100))
		vol1 := int(numOr(f[8], float64(vol0)))
		pan1 := hcs.Neg1 // 終了定位の指定なし
		if f[9] != "" {
			pan1 = i(pan(f[9]))
		}
		ch := c.nextSEChannel()
		c.emit(opSEAct, i(int(numOr(f[0], 0))), i(int(numOr(f[3], 0))), i(pan(f[7])), pan1,
			i(vol0), i(vol1), i(int(numOr(f[6], 0))), hcs.Str(strings.ToUpper(f[2])), i(ch))
		c.seActive.set(f[2], ch)
	}
	return nil
}

func (c *Ctx) tagPlay(a attrs) error {
	id, ok := find(c.r.Tables.BGM, a["storage"])
	if !ok {
		c.warnf("BGM %s の対応が無い", a["storage"])
		return nil
	}
	c.emit(opBGMPlay, i(0), i(int(a.numOr("time", 0))), i(1), i(int(a.numOr("volume", 100))), i(id))
	return nil
}

func (c *Ctx) tagPlayStop(a attrs) error {
	c.emit(opBGMStop, i(0), i(int(a.numOr("time", 0))), i(0))
	return nil
}

func (c *Ctx) tagInvisibleFrame(attrs) error {
	c.SetVar(varFrameHidden, 1)
	c.frameHide = true
	return nil
}

func (c *Ctx) tagVisibleFrame(attrs) error {
	c.SetVar(varFrameHidden, 0)
	c.frameHide = false
	return nil
}

var windowRe = regexp.MustCompile(`^txtwindow(\d+)$`)

// position frame=txtwindowNN はウィンドウの種類を替える。
// KAG の invisibleframe は枠の画像を空にするだけなので、ここで枠を指定し直すと枠は再び見える。
func (c *Ctx) tagPosition(a attrs) error {
	m := windowRe.FindStringSubmatch(a["frame"])
	if m == nil {
		c.warnf("position: frame=%s は未対応", a["frame"])
		return nil
	}
	if c.frameHide {
		c.SetVar(varFrameHidden, 0)
		c.frameHide = false
	}
	kind, _ := strconv.Atoi(m[1])
	c.setWindow(kind)
	return nil
}
