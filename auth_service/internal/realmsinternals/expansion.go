// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package realmsinternals

import (
	"errors"
	"sort"
	"strings"

	"github.com/golang/protobuf/proto"
	"go.chromium.org/luci/auth_service/internal/configs/validation"
	"go.chromium.org/luci/auth_service/internal/permissions"
	"go.chromium.org/luci/common/data/stringset"
	realmsconf "go.chromium.org/luci/common/proto/realms"
	"go.chromium.org/luci/server/auth/service/protocol"
)

var (
	ErrFinalized            = errors.New("conditions set has already been finalized")
	ErrNotFinalized         = errors.New("conditions set has not been finalized")
	ErrIndexMapEntryMissing = errors.New("the entry is not in the index map")
)

//   Normalizes and dedups conditions, maps them to integers.
//   Assumes all incoming realms_config_pb2.Condition are immutable and dedups
//   them by pointer, as well as by normalized values.
//   Also assumes the set of all possible *objects* ever passed to indexes(...) was
//   also passed to add_condition(...) first (so it could build id => index map).

//   This makes hot indexes(...) function fast by allowing to lookup ids instead
//   of (potentially huge) protobuf message values.

// ConditionsSet is used to normalize and dedup conditions, mapping them to integers.
type ConditionsSet struct {
	// normalized is a mapping from a serialized normalized protocol.Condition
	// to a pair (normalized *protocol.Condition, its unique index)
	normalized map[string]*conditionMapTuple

	// indexMapping from serialized realms_config to its index.
	indexMapping map[*realmsconf.Condition]uint32

	// finalized is true if finalize() was called, see finalize for more info.
	finalized bool
}

type conditionMapTuple struct {
	cond *protocol.Condition
	idx  uint32
}

// addCond adds a *Condition from realms.cfg definition to the set if it's
// not already there.
//
// Returns ErrFinalized -- if set has already been finalized
func (cs *ConditionsSet) addCond(cond *realmsconf.Condition) error {
	if cs.finalized {
		return ErrFinalized
	}
	if _, ok := cs.indexMapping[cond]; ok {
		return nil
	}

	norm := &protocol.Condition{}
	var attr string

	if cond.GetRestrict() != nil {
		condValues := make([]string, len(cond.GetRestrict().GetValues()))
		copy(condValues, cond.GetRestrict().GetValues())
		condSet := stringset.NewFromSlice(condValues...)
		attr = cond.GetRestrict().GetAttribute()
		norm.Op = &protocol.Condition_Restrict{
			Restrict: &protocol.Condition_AttributeRestriction{
				Attribute: attr,
				Values:    condSet.ToSortedSlice(),
			},
		}
	}

	idx := uint32(len(cs.normalized))
	if condTup, ok := cs.normalized[conditionKey(norm)]; ok {
		idx = condTup.idx
	}
	cs.normalized[conditionKey(norm)] = &conditionMapTuple{norm, idx}
	cs.indexMapping[cond] = idx
	return nil
}

// conditionKey generates a key by serializing a protocol.Condition.
func conditionKey(cond *protocol.Condition) string {
	key, err := proto.Marshal(cond)
	if err != nil {
		return ""
	}
	return string(key)
}

func sortConditions(conds []*protocol.Condition) {
	sort.Slice(conds, func(i, j int) bool {
		iAttr, jAttr := conds[i].GetRestrict().GetAttribute(), conds[j].GetRestrict().GetAttribute()
		iValsLen, jValsLen := len(conds[i].GetRestrict().GetValues()), len(conds[j].GetRestrict().GetValues())
		iVals, jVals := conds[i].GetRestrict().GetValues(), conds[j].GetRestrict().GetValues()

		if iAttr == jAttr {
			if iValsLen != jValsLen {
				return iValsLen < jValsLen
			}
			for idx, iVal := range iVals {
				return iVal < jVals[idx]
			}
		}
		return iAttr < jAttr
	})
}

// finalize finalizes the set by preventing any future addCond calls.
//
// Sorts the list of stored conditions by attribute first then by values.
// returns the final sorted list of protocol.Condition. Returns nil if
// ConditionSet is not finalized.
//
// Indexes returned by indexes() will refer to the indexes in this list.
func (cs *ConditionsSet) finalize() []*protocol.Condition {
	if cs.finalized {
		return nil
	}
	cs.finalized = true

	conds := []*protocol.Condition{}
	for _, curr := range cs.normalized {
		conds = append(conds, curr.cond)
	}
	sortConditions(conds)

	oldToNew := map[uint32]uint32{}

	for idx, cond := range conds {
		old := cs.normalized[conditionKey(cond)]
		oldToNew[old.idx] = uint32(idx)
	}

	for key, old := range cs.indexMapping {
		cs.indexMapping[key] = oldToNew[old]
	}

	return conds
}

// indexes returns a sorted slice of indexes
//
// Can be called only after finalize(). All given conditions must have previously
// been put into the set via addCond(). The returned indexes can have fewer
// elements if some conditions in conds are equivalent.
//
// The returned indexes is essentially a compact encoding of the overall AND
// condition expression in a binding.
func (cs *ConditionsSet) indexes(conds []*realmsconf.Condition) []uint32 {
	if !cs.finalized {
		return nil
	}
	if conds == nil {
		return nil
	}
	if len(conds) == 1 {
		if idx, ok := cs.indexMapping[conds[0]]; ok {
			return []uint32{idx}
		}
		return nil
	}

	indexesMap := map[uint32]bool{}

	for _, cond := range conds {
		v, ok := cs.indexMapping[cond]
		if !ok {
			return nil
		}
		indexesMap[v] = true
	}
	indexes := make([]uint32, 0, len(indexesMap))
	for idx := range indexesMap {
		indexes = append(indexes, idx)
	}

	sort.Slice(indexes, func(i, j int) bool {
		return indexes[i] < indexes[j]
	})

	return indexes
}

type RolesExpander struct {
	builtinRoles map[string]*permissions.Role
	customRoles  map[string]*realmsconf.CustomRole
	permissions  map[string]uint32
	roles        map[string]*IndexSet
}

func (re *RolesExpander) permIndex(name string) uint32 {
	idx, ok := re.permissions[name]
	if !ok {
		idx = uint32(len(re.permissions))
		re.permissions[name] = idx
	}
	return idx
}

func (re *RolesExpander) permIndexes(names ...string) []uint32 {
	res := make([]uint32, len(names))
	for idx, name := range names {
		res[idx] = re.permIndex(name)
	}
	return res
}

func (re *RolesExpander) role(roleName string) *IndexSet {
	perms, ok := re.roles[roleName]
	if ok {
		return perms
	}

	// TODO: --- maybe change validation const to permissions
	if strings.HasPrefix(roleName, validation.PrefixBuiltinRole) {
		role, ok := re.builtinRoles[roleName]
		if !ok {
			// do something
		}
		perms = indexSetFromSlice(re.permIndexes(role.Permissions...))
	} else if strings.HasPrefix(roleName, validation.PrefixCustomRole) {
		customRole, ok := re.customRoles[roleName]
		if !ok {
			// do something
		}
		perms = indexSetFromSlice(re.permIndexes(customRole.GetPermissions()...))
		for _, parent := range customRole.Extends {
			// I'm not sure if this is updating or just getting the union currently...
			perms.Update(re.role(parent))
		}
	}
	re.roles[roleName] = perms
	return perms
}

func (re *RolesExpander) sortedPermissions() (map[string]uint32, map[uint32]uint32) {
	perms := make([]string, 0, len(re.permissions))
	for k := range re.permissions {
		perms = append(perms, k)
	}
	sort.Strings(perms)
	permsMap := make(map[string]uint32, len(re.permissions))

	mapping := make(map[uint32]uint32, len(re.permissions))
	for newIdx, perm := range perms {
		permsMap[perm] = uint32(newIdx)
		oldIdx := re.permissions[perm]
		mapping[oldIdx] = uint32(newIdx)
	}
	return permsMap, mapping
}

type IndexSet struct {
	set map[uint32]bool
}

func (is *IndexSet) Add(v uint32) {
	is.set[v] = true
}

func indexSetFromSlice(src []uint32) *IndexSet {
	res := emptyIndexSet()
	for _, val := range src {
		res.set[val] = true
	}
	return res
}

func emptyIndexSet() *IndexSet {
	return &IndexSet{make(map[uint32]bool)}
}

// should just add all from other set
func (is *IndexSet) Update(other *IndexSet) {
	for k := range other.set {
		is.Add(k)
	}
}

func (is *IndexSet) ToSortedSlice() []uint32 {
	res := make([]uint32, 0, len(is.set))
	for k := range is.set {
		res = append(res, k)
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i] < res[j]
	})
	return res
}
