package cxdec

import (
	"bytes"
	"testing"
)

// テスト用の表（中身は適当な値。実際の表はゲームの .tpm にある）。
func testTable(t *testing.T) *Table {
	tpm := append([]byte("header"), controlBlockMark...)
	for n := len(controlBlockMark); n < 4096; n++ {
		tpm = append(tpm, byte(n*7+n>>8))
	}
	table, err := LoadTable(tpm)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestLoadTable(t *testing.T) {
	table := testTable(t)
	// 表は目印の文字列そのものから始まる
	if table[0] != 0x636e4520 { // " Enc"
		t.Errorf("表の先頭 = %#x", table[0])
	}
	if _, err := LoadTable([]byte("no table here")); err == nil {
		t.Error("表の無いデータを受け入れた")
	}
}

func TestGenerate(t *testing.T) {
	for seed := uint32(0); seed < 0x80; seed++ {
		p, err := generate(seed)
		if err != nil {
			t.Fatalf("種 %d: %v", seed, err)
		}
		if p.size > maxCodeSize || p.code[0].op != movEDIArg || p.code[len(p.code)-1].op != retn {
			t.Errorf("種 %d: 手順の形が不正 (size=%d)", seed, p.size)
		}
		q, _ := generate(seed)
		if len(p.code) != len(q.code) {
			t.Errorf("種 %d: 同じ種で違う手順になった", seed)
		}
	}
}

// 復号は XOR だけでできているので、2 回かけると元に戻る。
func TestDecryptTwiceRestores(t *testing.T) {
	d := NewDecoder(testTable(t))
	for _, size := range []int{0, 1, 100, boundaryOffset, 5000, 70000} {
		orig := make([]byte, size)
		for n := range orig {
			orig[n] = byte(n * 31)
		}
		for _, hash := range []uint32{0, 1, 0x12345678, 0xdd2a5ed5, 0xffffffff} {
			data := append([]byte(nil), orig...)
			if err := d.Decrypt(hash, data); err != nil {
				t.Fatal(err)
			}
			if size > 0 && bytes.Equal(data, orig) {
				t.Errorf("size=%d hash=%#x: 何も変わっていない", size, hash)
			}
			if err := d.Decrypt(hash, data); err != nil || !bytes.Equal(data, orig) {
				t.Errorf("size=%d hash=%#x: 2 回かけても元に戻らない", size, hash)
			}
		}
	}
}
