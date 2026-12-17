package cut71b

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/pithos-day/mahoyo-remaster-patcher/internal/golden"
	"github.com/pithos-day/mahoyo-remaster-patcher/internal/hcs"
)

// 参照実装（Python）が出した命令列 ops.json を読む。
// 引数は 整数 / ["s", 文字列] / ["U"] / ["x", 演算, a, b]、本文は [0x140, [["TEXT", 文字列, mode]]]。
func decodeArg(raw json.RawMessage) (hcs.Arg, error) {
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return hcs.Int(n), nil
	}
	var l []json.RawMessage
	if err := json.Unmarshal(raw, &l); err != nil || len(l) == 0 {
		return hcs.Arg{}, fmt.Errorf("引数が読めない: %s", raw)
	}
	var kind string
	json.Unmarshal(l[0], &kind)
	switch kind {
	case "U":
		return hcs.U, nil
	case "s":
		var s string
		json.Unmarshal(l[1], &s)
		return hcs.Str(s), nil
	case "x":
		var op uint32
		json.Unmarshal(l[1], &op)
		a, err := decodeArg(l[2])
		if err != nil {
			return hcs.Arg{}, err
		}
		b, err := decodeArg(l[3])
		return hcs.Expr(op, a, b), err
	}
	return hcs.Arg{}, fmt.Errorf("引数の種類が不明: %s", raw)
}

func goldenOps(t *testing.T) []hcs.Op {
	var raw []struct {
		Code uint32
		Args []json.RawMessage
	}
	var tuples [][2]json.RawMessage
	if err := json.Unmarshal(golden.Read(t, "ops.json"), &tuples); err != nil {
		t.Fatal(err)
	}
	for _, tu := range tuples {
		var r struct {
			Code uint32
			Args []json.RawMessage
		}
		json.Unmarshal(tu[0], &r.Code)
		json.Unmarshal(tu[1], &r.Args)
		raw = append(raw, r)
	}
	var ops []hcs.Op
	for _, r := range raw {
		op := hcs.Op{Code: r.Code}
		if r.Code == hcs.OpText {
			var l []json.RawMessage
			json.Unmarshal(r.Args[0], &l)
			json.Unmarshal(l[1], &op.Text)
			json.Unmarshal(l[2], &op.Mode)
		} else {
			for _, a := range r.Args {
				arg, err := decodeArg(a)
				if err != nil {
					t.Fatal(err)
				}
				op.Args = append(op.Args, arg)
			}
		}
		ops = append(ops, op)
	}
	return ops
}

func TestAssembleGolden(t *testing.T) {
	got, err := assemble(golden.Read(t, "7_1b.stub.dec"), goldenOps(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, golden.Read(t, "7_1b.dec")) {
		t.Error("組み立てた 7_1b が正解と一致しない")
	}
}

func TestPatch71Golden(t *testing.T) {
	got, err := patch71(golden.Read(t, "7_1.stub.dec"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, golden.Read(t, "7_1.dec")) {
		t.Error("書き換えた 7_1 が正解と一致しない")
	}
}

func TestBuildGolden(t *testing.T) {
	got, err := Build(golden.Read(t, "7-1b.ks"), golden.Read(t, "7_1.stub.dec"), golden.Read(t, "7_1b.stub.dec"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.S71, golden.Read(t, "7_1.dec")) {
		t.Error("7_1 が正解と一致しない")
	}
	if !bytes.Equal(got.S71B, golden.Read(t, "7_1b.dec")) {
		t.Error("7_1b が正解と一致しない")
	}
}

func TestPatchGolden(t *testing.T) {
	got, _, err := Patch(golden.Read(t, "7-1b.ks"), golden.Read(t, "data01100.stock.hfa"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, golden.Read(t, "data01100.hfa")) {
		t.Error("作った data01100.hfa が正解と一致しない")
	}
}
