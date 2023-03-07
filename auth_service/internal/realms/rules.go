package realms

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"go.chromium.org/luci/auth_service/internal/permissions"
	"go.chromium.org/luci/common/proto/realms"
	realmsAuth "go.chromium.org/luci/server/auth/realms"
	"go.chromium.org/luci/server/auth/service/protocol"
)

func ExpandRealms(db permissions.PermissionsDB, projectID string, realmsCfg *realms.RealmsCfg) *protocol.Realm {
	// check if project is internal
	isInternal := projectID == realmsAuth.InternalProject
	// validate again

	// make sure root realm exists
	// expand implicit bindings
	realmsMap := toRealmsMap(realmsCfg, []*realms.Binding{
		{
			Role: "role/luci.internal.system",
			Principals: []string{
				fmt.Sprintf("project:%s", projectID),
			},
		},
		{
			Role: "role/luci.internal.buildbucket.reader",
			Principals: []string{
				"group:buildbucket-internal-readers",
			},
		},
		{
			Role: "role/luci.internal.resultdb.reader",
			Principals: []string{
				"group:resultdb-internal-readers",
			},
		},
	})

	// visit realms in sorted order twice
	// sort once and remember?
	realmsMapKeys := make([]string, 0, len(realmsMap))
	realmsSorted := make([]*realms.Realm, len(realmsMap))
	for k := range realmsMap {
		realmsMapKeys = append(realmsMapKeys, k)
	}
	sort.Strings(realmsMapKeys)
	for idx, key := range realmsMapKeys {
		realmsSorted[idx] = realmsMap[key]
	}

	// prepopulate conditions set
	condsSet := &ConditionsSet{}
	for _, realm := range realmsSorted {
		for _, binding := range realm.GetBindings() {
			for _, cond := range binding.Conditions {
				condsSet.addCondition(cond)
			}
		}
	}

	// expand roles
	rolesExpander := &RolesExpander{}
	realmsExpander := &RealmsExpander{rolesExpander, condsSet, toRealmsMap(realmsCfg)}

	// expand realms

	//
	return nil
}

func toRealmsMap(cfg *realms.RealmsCfg, implicitRootBindings []*realms.Binding) map[string]*realms.Realm {
	realmsMap := make(map[string]*realms.Realm)
	for _, realm := range cfg.GetRealms() {
		realmsMap[realm.GetName()] = realm
	}
	root := &realms.Realm{
		Name: realmsAuth.RootRealm,
	}
	if _, ok := realmsMap[realmsAuth.RootRealm]; ok {
		root.Bindings = append(root.Bindings, implicitRootBindings...)
	}
	realmsMap[realmsAuth.RootRealm] = root
	return realmsMap
}

type RolesExpander struct {
	builtinRoles map[string]permissions.Role
	customRoles  map[string][]*realms.CustomRole
	permissions  map[string]uint32
	roles        map[string]*IndexSet
}

func (roe *RolesExpander) permIndex(name string) uint32 {
	idx, ok := roe.permissions[name]
	if !ok {
		idx = uint32(len(roe.permissions))
		roe.permissions[name] = idx
	}
	return idx
}

func (roe *RolesExpander) permIndexes(perms ...string) []uint32 {
	res := make([]uint32, len(perms))
	for idx, perm := range perms {
		res[idx] = roe.permIndex(perm)
	}
	return res
}

func (roe *RolesExpander) role(role string) *PermsTuple {
	var ok bool
	perms := &IndexSet{}
	if perms, ok = roe.roles[role]; ok {
		return &PermsTuple{role, perms}
	}

	if strings.HasPrefix(role, "role/") {
		perms = IndexSetFromSlice(roe.permIndexes(roe.builtinRoles[role].Permissions...))
	} else if strings.HasPrefix(role, "customRole/") {
		customRole := roe.customRoles[role]
		perms := IndexSet{}
		for _, role := range customRole {
			for _, parent := range role.Extends {
				perms.Update(roe.role(parent).set.Value())
			}
		}
	}
	roe.roles[role] = perms
	return &PermsTuple{role, perms}
}

func (roe *RolesExpander) sortedPermissions() ([]string, map[uint32]uint32) {
	keys := make([]string, 0, len(roe.permissions))
	for k := range roe.permissions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	mapping := make(map[uint32]uint32, len(roe.permissions))
	for newIdx, k := range keys {
		oldIdx := roe.permissions[k]
		mapping[oldIdx] = uint32(newIdx)
	}
	return keys, mapping
}

// func (roe *RolesExpander) sortedPermissions

type ConditionsSet struct {
	normalized map[*realms.Condition]*ConditionsTuple
	mapping    map[*realms.Condition]uint32
	finalized  bool
}

func (c *ConditionsSet) addCondition(cond *realms.Condition) {
	if c.finalized {

	}
	if _, ok := c.mapping[cond]; ok {
		return
	}

}

func (c *ConditionsSet) finalize() {
	if c.finalized {
		return
	}
	c.finalized = true
}

func (c *ConditionsSet) indexes(conds []*realms.Condition) []*ConditionsTuple {
	// check that it's finalized
	// check that there are actually something here
	condsTuples := make([]*ConditionsTuple, len(conds))
	condsMap := make(map[string]*realms.Condition, len(conds))
	condsSorted := make([]string, len(conds))

	for idx, cond := range conds {
		attr := cond.GetRestrict().Attribute
		condsMap[attr] = cond
		condsSorted[idx] = attr
	}
	sort.Strings(condsSorted)
	for idx, cond := range condsSorted {
		condsTuples[idx] = &ConditionsTuple{
			condition: condsMap[cond],
			index:     uint32(idx),
		}
	}
	return condsTuples
}

type RealmsExpander struct {
	roles    *RolesExpander
	condsSet *ConditionsSet
	realms   map[string]*realms.Realm
}

func (rlmse *RealmsExpander) perPrincipalBindings(realm string) ([]*BindingsTuple, error) {
	bindings := []*BindingsTuple{}
	r := rlmse.realms[realm]
	if r.GetName() != realm {
		return nil, errors.New("realm name mismatch")
	}
	for _, b := range r.Bindings {
		perms := rlmse.roles.role(b.GetRole())
		conds := rlmse.condsSet.indexes(b.GetConditions())
		for _, principal := range b.GetPrincipals() {
			bindings = append(bindings, &BindingsTuple{principal, perms, conds})
		}
	}
	return nil, nil
}
