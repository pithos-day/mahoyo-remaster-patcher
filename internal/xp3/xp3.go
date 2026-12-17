// Package xp3 は原作（吉里吉里）のアーカイブ .xp3 からファイルを取り出す。
//
//	[11] 識別子, u64 目次の位置（0x17 を指すときは、0x20 に本当の位置がある）
//	目次: u8 圧縮フラグ, (圧縮時 u64 圧縮後サイズ,) u64 サイズ, 本体（zlib）
//	目次の中身は "File" チャンクの並びで、その中に info / segm / adlr チャンクがある
package xp3

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/adler32"
	"io"
	"os"
	"unicode/utf16"
)

var magic = []byte("XP3\r\n \n\x1a\x8b\x67\x01")

// 目次の位置が直接書かれず、0x17 の「つなぎ」を経由する形式の印。
const cushionFlag = 0x80

type segment struct {
	compressed   bool
	offset       int64
	size, packed int64
}

// Entry はアーカイブ内の 1 ファイル。
type Entry struct {
	Name      string
	Encrypted bool
	Adler32   uint32 // 元のファイルの adler32。暗号の鍵にも使われる
	segments  []segment
}

// Archive は開いたアーカイブ。
type Archive struct {
	f       *os.File
	entries map[string]*Entry
}

// Decrypter は暗号化されたファイルをその場で復号する。
type Decrypter interface {
	Decrypt(hash uint32, data []byte) error
}

func Open(path string) (*Archive, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	a := &Archive{f: f, entries: map[string]*Entry{}}
	if err := a.readIndex(); err != nil {
		f.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return a, nil
}

func (a *Archive) Close() error { return a.f.Close() }

func (a *Archive) readAt(off int64, n int64) ([]byte, error) {
	if n < 0 || n > 1<<31 {
		return nil, errors.New("サイズが不正")
	}
	b := make([]byte, n)
	_, err := a.f.ReadAt(b, off)
	return b, err
}

func (a *Archive) readIndex() error {
	h, err := a.readAt(0, 11+8)
	if err != nil || !bytes.Equal(h[:11], magic) {
		return errors.New("XP3 ではない")
	}
	off := int64(binary.LittleEndian.Uint64(h[11:]))
	head, err := a.readAt(off, 17)
	if err != nil {
		return err
	}
	if head[0] == cushionFlag {
		off = int64(binary.LittleEndian.Uint64(head[9:]))
		if head, err = a.readAt(off, 17); err != nil {
			return err
		}
	}
	var index []byte
	if head[0] == 1 {
		packed, err := a.readAt(off+17, int64(binary.LittleEndian.Uint64(head[1:])))
		if err != nil {
			return err
		}
		if index, err = inflate(packed); err != nil {
			return err
		}
	} else if index, err = a.readAt(off+9, int64(binary.LittleEndian.Uint64(head[1:]))); err != nil {
		return err
	}
	return eachChunk(index, func(tag string, body []byte) error {
		if tag != "File" {
			return nil
		}
		e := &Entry{}
		err := eachChunk(body, func(tag string, b []byte) error {
			switch tag {
			case "info":
				if len(b) < 22 {
					return errors.New("info が短い")
				}
				e.Encrypted = binary.LittleEndian.Uint32(b) != 0
				n := int(binary.LittleEndian.Uint16(b[20:]))
				if len(b) < 22+2*n {
					return errors.New("info の名前が途中で切れている")
				}
				u := make([]uint16, n)
				for k := range u {
					u[k] = binary.LittleEndian.Uint16(b[22+2*k:])
				}
				e.Name = string(utf16.Decode(u))
			case "segm":
				for ; len(b) >= 28; b = b[28:] {
					e.segments = append(e.segments, segment{
						compressed: binary.LittleEndian.Uint32(b)&7 != 0,
						offset:     int64(binary.LittleEndian.Uint64(b[4:])),
						size:       int64(binary.LittleEndian.Uint64(b[12:])),
						packed:     int64(binary.LittleEndian.Uint64(b[20:])),
					})
				}
			case "adlr":
				if len(b) >= 4 {
					e.Adler32 = binary.LittleEndian.Uint32(b)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		a.entries[e.Name] = e
		return nil
	})
}

// eachChunk は「4 文字のタグ, u64 長さ, 本体」の並びを順に渡す。
func eachChunk(b []byte, f func(tag string, body []byte) error) error {
	for len(b) >= 12 {
		n := binary.LittleEndian.Uint64(b[4:])
		if n > uint64(len(b)-12) {
			return errors.New("チャンクが途中で切れている")
		}
		if err := f(string(b[:4]), b[12:12+n]); err != nil {
			return err
		}
		b = b[12+n:]
	}
	return nil
}

func inflate(b []byte) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// Read はファイルを取り出す。暗号化されていれば dec で復号し、adler32 で中身を確かめる。
func (a *Archive) Read(name string, dec Decrypter) ([]byte, error) {
	e, ok := a.entries[name]
	if !ok {
		return nil, fmt.Errorf("%s がアーカイブにない", name)
	}
	var out []byte
	for _, s := range e.segments {
		b, err := a.readAt(s.offset, s.packed)
		if err != nil {
			return nil, err
		}
		if s.compressed {
			if b, err = inflate(b); err != nil {
				return nil, err
			}
		}
		out = append(out, b...)
	}
	if e.Encrypted {
		if dec == nil {
			return nil, fmt.Errorf("%s は暗号化されている", name)
		}
		if err := dec.Decrypt(e.Adler32, out); err != nil {
			return nil, err
		}
	}
	if adler32.Checksum(out) != e.Adler32 {
		return nil, fmt.Errorf("%s: 取り出した中身のチェックサムが合わない", name)
	}
	return out, nil
}
