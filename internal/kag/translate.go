package kag

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/hcs"
)

var pageRe = regexp.MustCompile(`^\*page(\d+)`)

// TextFunc は本文 1 行を命令にする。last はその行がページ最後の本文かどうか。
type TextFunc func(c *Ctx, line string, last bool) error

// Translate は ks（原作シナリオ全文）を命令列に変換して c.Ops に足す。
// 本文の行は onText に渡す。"*tladata" 以降（素材の読み込み表）は読まない。
func Translate(ks string, c *Ctx, onText TextFunc) error {
	var lines []string
	for _, l := range strings.Split(strings.SplitN(ks, "\n*tladata", 2)[0], "\n") {
		if l != "" && !strings.HasPrefix(l, ";") {
			lines = append(lines, l)
		}
	}
	inScript := false
	for n, l := range lines {
		switch {
		case strings.HasPrefix(l, "@iscript"):
			inScript = true
			continue
		case strings.HasPrefix(l, "@endscript"):
			inScript = false
			continue
		case inScript:
			continue
		}
		if m := pageRe.FindStringSubmatch(l); m != nil {
			p, _ := strconv.Atoi(m[1])
			c.emit(opPage, i(p))
			continue
		}
		if strings.HasPrefix(l, "*") {
			continue
		}
		if strings.HasPrefix(l, "@") {
			f := strings.FieldsFunc(l[1:], unicode.IsSpace)
			if len(f) == 0 {
				continue
			}
			switch tag := f[0]; {
			case tag == "r":
				c.emit(opLineBreak)
			case tag == "pg":
			case controlTags[tag]:
			case unsupportedTags[tag] || tags[tag] == nil:
				c.warnf("@%s は未対応", tag)
			default:
				if err := tags[tag](c, parseAttrs(l)); err != nil {
					return err
				}
			}
			continue
		}
		// 本文の行。次の本文より先に @pg か次のページが来れば、ページ最後の行
		c.Flush(0, true)
		last := false
		for _, nl := range lines[n+1:] {
			if strings.HasPrefix(nl, "@pg") || strings.HasPrefix(nl, "*page") {
				last = true
				break
			}
			if !strings.HasPrefix(nl, "@") && !strings.HasPrefix(nl, "*") {
				break
			}
		}
		if err := onText(c, l, last); err != nil {
			return err
		}
	}
	return nil
}

// Text は本文を表示する命令を足す。
func (c *Ctx) Text(text string, mode int) {
	c.Ops = append(c.Ops, hcs.Op{Code: hcs.OpText, Text: text, Mode: mode})
}

// Emit は任意の命令を足す。
func (c *Ctx) Emit(code uint32, args ...hcs.Arg) { c.emit(code, args...) }
