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

	"go.chromium.org/luci/auth_service/internal/configs/validation"
	"go.chromium.org/luci/auth_service/internal/permissions"
	"go.chromium.org/luci/common/data/sortby"
	"go.chromium.org/luci/common/data/stringset"
	lucierr "go.chromium.org/luci/common/errors"
	realmsconf "go.chromium.org/luci/common/proto/realms"
	"go.chromium.org/luci/server/auth/realms"
	"go.chromium.org/luci/server/auth/service/protocol"

	"google.golang.org/protobuf/proto"
)

var (
	// ErrFinalized is used when the ConditionsSet has already been finalized
	// and further modifications are attempted.
	ErrFinalized = errors.New("conditions set has already been finalized")

	// ErrRoleNotFound is used when a role requested is not found in the internal permissionsDB.
	ErrRoleNotFound = errors.New("role does not exist in internal representation")

	// ErrImpossibleRole is used when there is an attempt to expand a role that is not allowed.
	ErrImpossibleRole = errors.New("role is impossible, does not include one of the approved prefixes")
)

//	ConditionsSet normalizes and dedups conditions, maps them to integers.
//	Assumes all incoming realmsconf.Condition are immutable and dedups
//	them by pointer, as well as by normalized values.
//	Also assumes the set of all possible *objects* ever passed to indexes(...) was
//	also passed to addCond(...) first (so it could build id => index map).
//
// This makes hot indexes(...) function fast by allowing to lookup ids instead
// of (potentially huge) protobuf message values.
type ConditionsSet struct {
	// normalized is a mapping from a serialized normalized protocol.Condition
	// to a pair (normalized *protocol.Condition, its unique index)
	normalized map[string]*conditionMapTuple

	// indexMapping from serialized realms_config to its index.
	indexMapping map[*realmsconf.Condition]uint32

	// finalized is true if finalize() was called, see finalize for more info.
	finalized bool
}

// conditionMapTuple is to represent the entries of normalized, reflects
// what index a Condition is tied to.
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

// sortConditions sorts a given conditions slice by attribute first
// then by values.
func sortConditions(conds []*protocol.Condition) {
	sort.Slice(conds, sortby.Chain{
		func(i, j int) bool {
			return conds[i].GetRestrict().GetAttribute() < conds[j].GetRestrict().GetAttribute()
		},
		func(i, j int) bool {
			iValsLen, jValsLen := len(conds[i].GetRestrict().GetValues()), len(conds[j].GetRestrict().GetValues())
			iVals, jVals := conds[i].GetRestrict().GetValues(), conds[j].GetRestrict().GetValues()
			if iValsLen == jValsLen {
				for idx, iVal := range iVals {
					if iVal == jVals[idx] {
						continue
					}
					return iVal < jVals[idx]
				}
			}
			return iValsLen < jValsLen
		},
	}.Use)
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

	indexesSet := EmptyIndexSet()

	for _, cond := range conds {
		v, ok := cs.indexMapping[cond]
		if !ok {
			return nil
		}
		indexesSet.Add(v)
	}

	return indexesSet.ToSortedSlice()
}

// IndexSet is a set data structure for managing indexes when expanding realms and permissions.
type IndexSet struct {
	set map[uint32]struct{}
}

// Add adds a given uint32 to the index set.
func (is *IndexSet) Add(v uint32) {
	is.set[v] = struct{}{}
}

// Remove deletes the given element from the index set.
func (is *IndexSet) Remove(v uint32) {
	delete(is.set, v)
}

// Len returns the length of this IndexSet.
func (is *IndexSet) Len() int {
	return len(is.set)
}

// IndexSetFromSlice converts a given slice of indexes and returns an IndexSet from them.
func IndexSetFromSlice(src []uint32) *IndexSet {
	res := EmptyIndexSet()
	for _, val := range src {
		res.set[val] = struct{}{}
	}
	return res
}

// EmptyIndexSet initializes and returns an empty IndexSet.
func EmptyIndexSet() *IndexSet {
	return &IndexSet{make(map[uint32]struct{})}
}

// Update adds all indexes from other set.
func (is *IndexSet) Update(other *IndexSet) {
	for k := range other.set {
		is.Add(k)
	}
}

// ToSlice converts an IndexSet to a slice and returns it.
func (is *IndexSet) ToSlice() []uint32 {
	res := make([]uint32, 0, len(is.set))
	for k := range is.set {
		res = append(res, k)
	}
	return res
}

// ToSortedSlice converts an IndexSet to a slice and then sorts the indexes, returning the
// result.
func (is *IndexSet) ToSortedSlice() []uint32 {
	res := is.ToSlice()
	sort.Slice(res, func(i, j int) bool {
		return res[i] < res[j]
	})
	return res
}

<<<<<<< HEAD
// RolesExpander keeps track of permissions and role -> [permission] expansions.
//
// Permissions are represented internally as integers to speed up set operations.
//
// Should be used only with validated realmsconf.RealmsCfg.
type RolesExpander struct {
	// builtinRoles is a mapping from roleName -> *permissions.Role
	// these are generated from the permissions.cfg and translated to permissions
	// db which is where these roles come from. If a role is not found here
	// then it has not been defined in the permissions.cfg. This is assumed
	// final state and should not be modified.
	builtinRoles map[string]*permissions.Role

	// customRoles is a mapping from roleName -> *realmsconf.CustomRole
	// this mapping will be generated from permissionsDB and is defined in
	// permissisions.go when the DB is initialized. This is assumed final
	// state and should not be modifed.
	customRoles map[string]*realmsconf.CustomRole

	// permissions is a mapping from permission name to the internal index
	// all permissions are converted to a uint32 index for faster queries
	// this is the list of all declared permissions, this is initially definied
	// in permissions.cfg and initialized in permissionsDB. This is assumed
	// final state and should not be modified.
	permissions map[string]uint32

	// roles contains role to permissions mapping, keyed by roleName
	// this mapping contains a set of all the permissions a given role
	// is associated with.
=======
// RolesExpander keeps track of permissions and `role => [permission]` expansions
//
// Permissions are represented internally as integers to speed up set operations.
// The mapping from a permission to a corresponding integer is lazily built and should
// be considered arbitrary (it depends on the order of method calls). But it doesn't matter
// since in the end we relabel all permissions according to their indexes in the final sorted
// list of permissions.
//
// Should be used only with validated realmsconf.RealmsCfg, may cause stack overflow
// or raise random exceptions otherwise.
type RolesExpander struct {
	// builtinRoles
	builtinRoles map[string]*permissions.Role
	// customRoles
	customRoles map[string]*realmsconf.CustomRole
	// permissions
	permissions map[string]uint32
	// roles
>>>>>>> e6b77e357 ([auth-service]: Realms expander.)
	roles map[string]*IndexSet
}

// permIndex returns an internal index that represents the given permission string.
func (re *RolesExpander) permIndex(name string) uint32 {
	idx, ok := re.permissions[name]
	if !ok {
		idx = uint32(len(re.permissions))
		re.permissions[name] = idx
	}
	return idx
}

<<<<<<< HEAD
// permIndexes returns internal indexes representing the given permission strings.
=======
// permIndexes returns the indexes of given permission strings.
>>>>>>> e6b77e357 ([auth-service]: Realms expander.)
func (re *RolesExpander) permIndexes(names ...string) []uint32 {
	res := make([]uint32, len(names))
	for idx, name := range names {
		res[idx] = re.permIndex(name)
	}
	return res
}

<<<<<<< HEAD
// role returns an IndexSet of permissions for a given role.
//
// returns
//
// ErrRoleNotFound - if given roleName doesn't exist in permissionsDB
// ErrImpossiblerole - if roleName format is invalid
func (re *RolesExpander) role(roleName string) (*IndexSet, error) {
	if perms, ok := re.roles[roleName]; ok {
		return perms, nil
=======
// role returns an unsorted  IndexSet of permissions of the role.
func (re *RolesExpander) role(roleName string) *IndexSet {
	perms, ok := re.roles[roleName]
	if ok {
		return perms
>>>>>>> e6b77e357 ([auth-service]: Realms expander.)
	}

	var perms *IndexSet
	if strings.HasPrefix(roleName, validation.PrefixBuiltinRole) {
		role, ok := re.builtinRoles[roleName]
		if !ok {
			return nil, lucierr.Annotate(ErrRoleNotFound, "builtinRole: %s", roleName).Err()
		}
		perms = IndexSetFromSlice(re.permIndexes(role.Permissions...))
	} else if strings.HasPrefix(roleName, validation.PrefixCustomRole) {
		customRole, ok := re.customRoles[roleName]
		if !ok {
			return nil, lucierr.Annotate(ErrRoleNotFound, "customRole: %s", roleName).Err()
		}
		perms = IndexSetFromSlice(re.permIndexes(customRole.GetPermissions()...))
		for _, parent := range customRole.Extends {
			parentRole, err := re.role(parent)
			if err != nil {
				return nil, err
			}
			perms.Update(parentRole)
		}
	} else {
		return nil, ErrImpossibleRole
	}

	re.roles[roleName] = perms
	return perms, nil
}

<<<<<<< HEAD
// sortedPermissions returns a sorted slice of permissions and slice
// mapping old -> new indexes.
func (re *RolesExpander) sortedPermissions() ([]string, []uint32) {
=======
// sortedPermissions returns a sorted list of permission and a old->new index mapping.
func (re *RolesExpander) sortedPermissions() (map[string]uint32, map[uint32]uint32) {
>>>>>>> e6b77e357 ([auth-service]: Realms expander.)
	perms := make([]string, 0, len(re.permissions))
	for k := range re.permissions {
		perms = append(perms, k)
	}
	sort.Strings(perms)

	mapping := make([]uint32, len(re.permissions))
	for newIdx, perm := range perms {
		oldIdx := re.permissions[perm]
		mapping[oldIdx] = uint32(newIdx)
	}
<<<<<<< HEAD
	return perms, mapping
=======
	return permsMap, mapping
}

// IndexSet is a set datastructure for managing indexes when expanding realms and permissions.
type IndexSet struct {
	set map[uint32]struct{}
}

// Add adds a given uint32 to the index set.
func (is *IndexSet) Add(v uint32) {
	is.set[v] = struct{}{}
}

// Remove deletes the given element from the index set.
func (is *IndexSet) Remove(v uint32) {
	delete(is.set, v)
}

// indexSetFromSlice converts a given slice of indexes and returns an IndexSet from them.
func indexSetFromSlice(src []uint32) *IndexSet {
	res := emptyIndexSet()
	for _, val := range src {
		res.set[val] = struct{}{}
	}
	return res
}

// emptyIndexSet initializes and returns an empty IndexSet.
func emptyIndexSet() *IndexSet {
	return &IndexSet{make(map[uint32]struct{})}
}

// should just add all from other set
func (is *IndexSet) Update(other *IndexSet) {
	for k := range other.set {
		is.Add(k)
	}
}

// toSortedSlice converts and IndexSet to a slice and then sorts the indexes, returning the
// result.
func (is *IndexSet) ToSortedSlice() []uint32 {
	res := make([]uint32, 0, len(is.set))
	for k := range is.set {
		res = append(res, k)
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i] < res[j]
	})
	return res
>>>>>>> e6b77e357 ([auth-service]: Realms expander.)
}

// RealmsExpander helps traverse the realm inheritance graph.
type RealmsExpander struct {
	rolesExpander *RolesExpander
	condsSet      *ConditionsSet
	// realms is a mapping from realm name -> *realmsconf.Realm
	realms map[string]*realmsconf.Realm
	// data is a mapping from realm name -> *protocol.RealmData.
	data map[string]*protocol.RealmData
}

// parents returns the list of immediate parents given a realm.
func parents(realm *realmsconf.Realm) []string {
	if realm.GetName() == realms.RootRealm {
		return nil
	}
	res := []string{}
	res = append(res, realms.RootRealm)
	for _, name := range realm.Extends {
		if name != realms.RootRealm {
			res = append(res, name)
		}
	}
	return res
}

type principalBindings struct {
	name        string
	permissions *IndexSet
	conditions  []uint32
}

// perPrincipalBindings returns a slice of principalBindings.
//
// Visits all bindings in the realm and its parent realms. Returns a lot
// of duplicates. It's the caller's jobe to skip them.
func (rlme *RealmsExpander) perPrincipalBindings(realm string) []*principalBindings {
	r, ok := rlme.realms[realm]
	if !ok {
		return nil
	}
	if r.GetName() != realm {
		return nil
	}
	pBindings := []*principalBindings{}
	for _, b := range r.Bindings {
		perms := rlme.rolesExpander.role(b.GetRole())
		conds := rlme.condsSet.indexes(b.GetConditions())
		for _, principal := range b.GetPrincipals() {
			pBindings = append(pBindings, &principalBindings{principal, perms, conds})
		}
	}

	for _, parent := range parents(r) {
		pBindings = append(pBindings, rlme.perPrincipalBindings(parent)...)
	}
	return pBindings
}

// realmData returns calculated protocol.RealmData for a given realm.
func (rlme *RealmsExpander) realmData(name string, extends []*protocol.RealmData) *protocol.RealmData {
	_, ok := rlme.data[name]
	if !ok {
		rlm, dok := rlme.realms[name]
		if !dok {
			// do something
		}
		for _, p := range parents(rlm) {
			extends = append(extends, rlme.realmData(p, extends))
		}
		rlme.data[name] = deriveRealmData(rlm, extends)
	}
	return rlme.data[name]
}

// deriveRealmData calculates the protocol.RealmData from the realm config and parent data.
func deriveRealmData(realm *realmsconf.Realm, extends []*protocol.RealmData) *protocol.RealmData {
	enforceInService := stringset.NewFromSlice(realm.EnforceInService...)
	for _, d := range extends {
		enforceInService.AddAll(d.EnforceInService)
	}
	if len(enforceInService) == 0 {
		return nil
	}
	return &protocol.RealmData{
		EnforceInService: enforceInService.ToSortedSlice(),
	}
}
