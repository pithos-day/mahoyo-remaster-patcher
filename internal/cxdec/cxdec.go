// Package cxdec は原作（吉里吉里）のアーカイブにかかっている暗号 "cxdec" を解く。
//
// ファイルごとのハッシュ値から小さな計算手順（プログラム）を乱数で組み立て、それを実行して
// 鍵を得る方式。計算手順の一部は、ゲーム付属の .tpm にある 4096 バイトの表を引く。
// 手順の組み立て方は GARbro（morkt, MIT）の CxEncryption を参考にした。
package cxdec

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// 「魔法使いの夜」用の設定値。
const (
	boundaryMask   = 0x22a // 前半と後半の境目 = (ハッシュ & mask) + offset
	boundaryOffset = 0x2a2
)

// 乱数で選んだ番号を、実際の処理の種類に並べ替える表（ゲームごとに違う）。
var (
	prologOrder = [3]int{1, 0, 2}
	oddOrder    = [6]int{3, 2, 1, 4, 5, 0}
	evenOrder   = [8]int{7, 6, 5, 1, 0, 3, 4, 2}
)

// プログラムの大きさの上限（元は x86 の機械語で 0x80 バイト）。
const maxCodeSize = 0x80

const controlBlockMark = " Encryption control block"

// Table は .tpm から取り出した 1024 語の表。
type Table [1024]uint32

// LoadTable は .tpm の中身から表を取り出す。
func LoadTable(tpm []byte) (*Table, error) {
	p := bytes.Index(tpm, []byte(controlBlockMark))
	if p < 0 || p+4096 > len(tpm) {
		return nil, errors.New("tpm に暗号の表が見つからない")
	}
	var t Table
	for n := range t {
		t[n] = binary.LittleEndian.Uint32(tpm[p+4*n:])
	}
	return &t, nil
}

type opcode int

const (
	movEDIArg opcode = iota
	pushEBX
	popEBX
	pushECX
	popECX
	movEBXEAX
	movEAXEDI
	movECXEBX
	andECX0F
	shrEBX1
	shlEAX1
	shrEAXCL
	shlEAXCL
	orEAXEBX
	notEAX
	negEAX
	decEAX
	incEAX
	addEAXEBX
	subEAXEBX
	imulEAXEBX
	addEAXImm
	subEAXImm
	andEBXImm
	andEAXImm
	xorEAXImm
	movEAXImm
	movEAXIndirect
	retn
)

type instr struct {
	op  opcode
	imm uint32
}

// program は組み立て中・組み立て済みの計算手順。
type program struct {
	seed uint32
	code []instr
	size int // 機械語にしたときのバイト数。上限を超えたら組み立て失敗
}

func (p *program) rnd() uint32 {
	o := p.seed
	p.seed = 1103515245*o + 12345
	return p.seed ^ o<<16 ^ o>>16
}

// room は n バイトの空きがあれば確保する。
func (p *program) room(n int) bool {
	if p.size+n > maxCodeSize {
		return false
	}
	p.size += n
	return true
}

func (p *program) emit(op opcode, n int) bool {
	if !p.room(n) {
		return false
	}
	p.code = append(p.code, instr{op: op})
	return true
}

// imm は直前の命令に 32 ビットの即値を付ける。
// 空きが無くて失敗するときも、引数の乱数は呼び出し側で消費済みになる（元の実装と同じ順序）。
func (p *program) imm(v uint32) bool {
	if !p.room(4) {
		return false
	}
	p.code[len(p.code)-1].imm = v
	return true
}

func (p *program) prolog() bool {
	switch prologOrder[p.rnd()%3] {
	case 2: // 表から引く
		return p.room(5) && p.emit(movEAXImm, 2) && p.imm(p.rnd()&0x3ff) && p.emit(movEAXIndirect, 0)
	case 1:
		return p.emit(movEAXEDI, 2)
	}
	return p.emit(movEAXImm, 1) && p.imm(p.rnd())
}

func (p *program) even() bool {
	switch evenOrder[p.rnd()&7] {
	case 0:
		return p.emit(notEAX, 2)
	case 1:
		return p.emit(decEAX, 1)
	case 2:
		return p.emit(negEAX, 2)
	case 3:
		return p.emit(incEAX, 1)
	case 4:
		return p.room(5) && p.emit(andEAXImm, 1) && p.imm(0x3ff) && p.emit(movEAXIndirect, 3)
	case 5: // 隣り合うビットを入れ替える
		return p.emit(pushEBX, 1) && p.emit(movEBXEAX, 2) && p.emit(andEBXImm, 2) && p.imm(0xaaaaaaaa) &&
			p.emit(andEAXImm, 1) && p.imm(0x55555555) && p.emit(shrEBX1, 2) && p.emit(shlEAX1, 2) &&
			p.emit(orEAXEBX, 2) && p.emit(popEBX, 1)
	case 6:
		return p.emit(xorEAXImm, 1) && p.imm(p.rnd())
	}
	op := subEAXImm
	if p.rnd()&1 != 0 {
		op = addEAXImm
	}
	return p.emit(op, 1) && p.imm(p.rnd())
}

func (p *program) odd() bool {
	switch k := oddOrder[p.rnd()%6]; k {
	case 0, 1:
		shift := shrEAXCL
		if k == 1 {
			shift = shlEAXCL
		}
		return p.emit(pushECX, 1) && p.emit(movECXEBX, 2) && p.emit(andECX0F, 3) && p.emit(shift, 2) && p.emit(popECX, 1)
	case 2:
		return p.emit(addEAXEBX, 2)
	case 3:
		return p.emit(negEAX, 2) && p.emit(addEAXEBX, 2)
	case 4:
		return p.emit(imulEAXEBX, 3)
	}
	return p.emit(subEAXEBX, 2)
}

// sub は深さ depth-1 の式を、2 通りの形のどちらかで作る。
func (p *program) sub(depth int) bool {
	if p.rnd()&1 != 0 {
		return p.binary(depth - 1)
	}
	return p.unary(depth - 1)
}

// binary は「式 (演算) 式」の形。
func (p *program) binary(depth int) bool {
	if depth == 1 {
		return p.prolog()
	}
	return p.emit(pushEBX, 1) && p.sub(depth) && p.emit(movEBXEAX, 2) && p.sub(depth) && p.odd() && p.emit(popEBX, 1)
}

// unary は「式に 1 項の変換をかける」形。
func (p *program) unary(depth int) bool {
	if depth == 1 {
		return p.prolog()
	}
	return p.sub(depth) && p.even()
}

// generate は種から計算手順を組み立てる。大きすぎたら式の深さを 1 ずつ減らしてやり直す。
// やり直すときも乱数の状態は戻さない（元の実装の挙動。戻すと別の手順になり復号に失敗する）。
func generate(seed uint32) (*program, error) {
	p := &program{seed: seed}
	for depth := 5; depth > 0; depth-- {
		p.code, p.size = nil, 0
		if p.room(5) && p.emit(movEDIArg, 4) && p.binary(depth) && p.room(5) && p.emit(retn, 1) {
			return p, nil
		}
	}
	return nil, errors.New("cxdec: 計算手順を組み立てられない")
}

func (p *program) run(arg uint32, t *Table) uint32 {
	var eax, ebx, ecx, edi uint32
	var stack []uint32
	pop := func() uint32 {
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return v
	}
	for _, in := range p.code {
		switch in.op {
		case movEDIArg:
			edi = arg
		case pushEBX:
			stack = append(stack, ebx)
		case popEBX:
			ebx = pop()
		case pushECX:
			stack = append(stack, ecx)
		case popECX:
			ecx = pop()
		case movEBXEAX:
			ebx = eax
		case movEAXEDI:
			eax = edi
		case movECXEBX:
			ecx = ebx
		case andECX0F:
			ecx &= 15
		case shrEBX1:
			ebx >>= 1
		case shlEAX1:
			eax <<= 1
		case shrEAXCL:
			eax >>= ecx
		case shlEAXCL:
			eax <<= ecx
		case orEAXEBX:
			eax |= ebx
		case notEAX:
			eax = ^eax
		case negEAX:
			eax = -eax
		case decEAX:
			eax--
		case incEAX:
			eax++
		case addEAXEBX:
			eax += ebx
		case subEAXEBX:
			eax -= ebx
		case imulEAXEBX:
			eax *= ebx
		case addEAXImm:
			eax += in.imm
		case subEAXImm:
			eax -= in.imm
		case andEBXImm:
			ebx &= in.imm
		case andEAXImm:
			eax &= in.imm
		case xorEAXImm:
			eax ^= in.imm
		case movEAXImm:
			eax = in.imm
		case movEAXIndirect:
			eax = t[eax]
		case retn:
			return eax
		}
	}
	return eax
}

// Decoder は 1 つのゲーム（1 つの表）用の復号器。
type Decoder struct {
	table    *Table
	programs map[uint32]*program // 種（0..127）ごとに作った手順
}

func NewDecoder(t *Table) *Decoder { return &Decoder{table: t, programs: map[uint32]*program{}} }

func (d *Decoder) program(seed uint32) (*program, error) {
	if p, ok := d.programs[seed]; ok {
		return p, nil
	}
	p, err := generate(seed)
	if err != nil {
		return nil, err
	}
	d.programs[seed] = p
	return p, nil
}

// decode は buf（ファイル内の offset から始まる部分）を鍵 key で復号する。
func (d *Decoder) decode(key uint32, offset int, buf []byte) error {
	p, err := d.program(key & 0x7f)
	if err != nil {
		return err
	}
	h := key >> 7
	r1, r2 := p.run(h, d.table), p.run(^h, d.table)
	// 2 か所だけ別の値を重ね、全体には 1 バイトの鍵をかける
	pos1, pos2 := int(r2>>16), int(r2&0xffff)
	all := byte(r1)
	if pos1 == pos2 {
		pos2++
	}
	if all == 0 {
		all = 1
	}
	if pos2 >= offset && pos2 < offset+len(buf) {
		buf[pos2-offset] ^= byte(r1 >> 16)
	}
	if pos1 >= offset && pos1 < offset+len(buf) {
		buf[pos1-offset] ^= byte(r1 >> 8)
	}
	for n := range buf {
		buf[n] ^= all
	}
	return nil
}

// Decrypt は 1 ファイルをその場で復号する。hash はアーカイブの目次にあるそのファイルの adler32。
func (d *Decoder) Decrypt(hash uint32, data []byte) error {
	boundary := min(int(hash&boundaryMask)+boundaryOffset, len(data))
	if err := d.decode(hash, 0, data[:boundary]); err != nil {
		return err
	}
	if boundary < len(data) {
		return d.decode(hash>>16^hash, boundary, data[boundary:])
	}
	return nil
}

// LoadTableFromGame は原作のインストールフォルダの plugin/*.tpm から表を読む。
func LoadTableFromGame(dir string) (*Table, error) {
	plugin := filepath.Join(dir, "plugin")
	// パスに [ ] などが入っていても動くよう、Glob は使わない
	entries, err := os.ReadDir(plugin)
	if err != nil {
		return nil, err
	}
	var tpms []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".tpm") {
			tpms = append(tpms, filepath.Join(plugin, e.Name()))
		}
	}
	if len(tpms) != 1 {
		return nil, fmt.Errorf("%s に .tpm が 1 個だけある必要がある（%d 個あった）", plugin, len(tpms))
	}
	tpm, err := os.ReadFile(tpms[0])
	if err != nil {
		return nil, err
	}
	return LoadTable(tpm)
}
