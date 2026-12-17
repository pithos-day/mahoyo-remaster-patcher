package kag

// slotMap は追加した順を保つ map（キー → スロット番号）。
// 既にあるキーへの代入は位置を変えず、消してから入れ直すと末尾に付く。
type slotMap struct {
	keys []string
	m    map[string]int
}

func newSlotMap() *slotMap { return &slotMap{m: map[string]int{}} }

func (o *slotMap) get(k string) (int, bool) { v, ok := o.m[k]; return v, ok }

func (o *slotMap) set(k string, v int) {
	if _, ok := o.m[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.m[k] = v
}

// pop はキーを消して値を返す。
func (o *slotMap) pop(k string) (int, bool) {
	v, ok := o.m[k]
	if !ok {
		return 0, false
	}
	delete(o.m, k)
	for i, x := range o.keys {
		if x == k {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
	return v, true
}

// values は追加した順に値を並べる。
func (o *slotMap) values() []int {
	out := make([]int, len(o.keys))
	for i, k := range o.keys {
		out[i] = o.m[k]
	}
	return out
}

func (o *slotMap) clear() { o.keys, o.m = nil, map[string]int{} }
