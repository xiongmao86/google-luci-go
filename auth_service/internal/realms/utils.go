package realms

import "go.chromium.org/luci/common/proto/realms"

type IndexSet struct {
	set map[uint32]bool
}

func (is *IndexSet) Update(toAdd map[uint32]bool) {
	for item := range toAdd {
		is.set[item] = true
	}
}

func IndexSetFromSlice(slice []uint32) *IndexSet {
	is := &IndexSet{}
	is.AddAllSlice(slice)
	return is
}

func (is *IndexSet) Add(val uint32) {
	is.set[val] = true
}

func (is *IndexSet) AddAllSlice(vals []uint32) {
	for _, val := range vals {
		is.Add(val)
	}
}

func (is *IndexSet) Value() map[uint32]bool {
	return is.set
}

func (is *IndexSet) ToSlice() []uint32 {
	res := make([]uint32, len(is.set))
	idx := 0
	for item := range is.set {
		res[idx] = item
		idx++
	}
	return res
}

type PermsTuple struct {
	role string
	set  *IndexSet
}

type ConditionsTuple struct {
	condition *realms.Condition
	index     uint32
}

type BindingsTuple struct {
	principal  string
	permsTuple *PermsTuple
	condsTuple *ConditionsTuple
}
