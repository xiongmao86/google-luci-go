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
	"bytes"
	"context"
	"encoding/base64"
	"encoding/gob"
	"fmt"
	"sort"
	"sync"

	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/auth_service/internal/permissions"
	"go.chromium.org/luci/common/data/sortby"
	"go.chromium.org/luci/common/errors"
	realmsconf "go.chromium.org/luci/common/proto/realms"
	"go.chromium.org/luci/config"
	"go.chromium.org/luci/config/cfgclient"
	"go.chromium.org/luci/gae/service/info"
	"go.chromium.org/luci/server/auth/realms"
	"go.chromium.org/luci/server/auth/service/protocol"

	"golang.org/x/sync/errgroup"
)

// RealmsCfgRev is information about fetched or previously processed realms.cfg.
// Comes either from LUCI Config (then `config_body` is set, but `perms_rev`
// isn't) or from the datastore (then `perms_rev` is set, but `config_body`
// isn't). All other fields are always set.
type RealmsCfgRev struct {
	projectID    string
	configRev    string
	configDigest string

	// Thes two are mutually exclusive
	configBody []byte
	permsRev   string
}

const (
	Cria             = "services/chrome-infra-auth"
	CriaDev          = "services/chrome-infra-auth-dev"
	RealmsCfgPath    = "realms.cfg"
	RealmsDevCfgPath = "realms-dev.cfg"
)

type realmsMap struct {
	mu     *sync.Mutex
	cfgMap map[string]*config.Config
}

func CheckConfigChanges(permissionsDB *permissions.PermissionsDB, latest []*RealmsCfgRev, stored []*RealmsCfgRev) {
	// TODO(cjacomet): Implement
}

func UpdateRealms(revs []*RealmsCfgRev) {
	// TODO(cjacomet): Implement
}

func ExpandRealms(db *permissions.PermissionsDB, projectID string, realmsCfg *realmsconf.RealmsCfg) *protocol.Realms {
	internal := projectID == realms.InternalProject

	bindings := []*realmsconf.Binding{}
	if !internal {
		bindings = db.ImplicitRootBindings(projectID)
	}
	realmsMap := toRealmsMap(realmsCfg, bindings)

	realmsList := make([]*realmsconf.Realm, 0, len(realmsMap))
	for _, v := range realmsMap {
		realmsList = append(realmsList, v)
	}
	sort.Slice(realmsList, func(i, j int) bool {
		return realmsList[i].GetName() < realmsList[j].GetName()
	})
	customRolesMap := make(map[string]*realmsconf.CustomRole, len(realmsCfg.GetCustomRoles()))
	for _, r := range realmsCfg.GetCustomRoles() {
		customRolesMap[r.GetName()] = r
	}

	condsSet := &ConditionsSet{}
	for _, realm := range realmsList {
		for _, binding := range realm.Bindings {
			for _, cond := range binding.Conditions {
				condsSet.addCond(cond)
			}
		}
	}
	allConditions := condsSet.finalize()

	rolesExpander := RolesExpander{
		builtinRoles: db.Roles,
		customRoles:  customRolesMap,
	}
	realmsExpander := RealmsExpander{
		rolesExpander: &rolesExpander,
		condsSet:      condsSet,
		realms:        realmsMap,
	}

	type realmMappingObj struct {
		name       string
		permsThing map[string][]string
	}

	realmsReturn := []*realmMappingObj{}
	var permsToPrincipal map[string][]string

	for _, v := range realmsList {
		// Build a mapping from a principal + conditions to the permissions set.
		//
		// Each map entry ---- means principal is granted the given set of permissions
		// if all given conditions allow it.
		//
		// This step essentially deduplicates permission bindings that result from
		// expanding realms and role inheritance chains.
		principalToPerms := map[string]*IndexSet{}
		for _, principal := range realmsExpander.perPrincipalBindings(v.GetName()) {
			key := toKey(&principalPerms{principal: principal.name, conds: principal.conditions})
			principalToPerms[key] = principal.permissions
		}

		// Combine entries with the same set of permissions + conditions into one.
		//
		// Each map entry ---- means all principals are granted all given permissions
		// if all given conditions allow it.
		//
		// This step merges principal sets of identical bindings to have a more compact
		// final representation.
		permsToPrincipal = map[string][]string{}
		for wrap, perms := range principalToPerms {
			wrapObj := toEntry(wrap)
			permsNorm := perms.ToSortedSlice()
			wrapObjTwo := &principalPerms{
				conds: wrapObj.conds,
				perms: permsNorm,
			}
			key := toKey(wrapObjTwo)
			permsToPrincipal[key] = append(permsToPrincipal[key], wrapObj.principal)
		}
		realmsReturn = append(realmsReturn, &realmMappingObj{v.GetName(), permsToPrincipal})
	}

	perms, indexMap := rolesExpander.sortedPermissions()

	permsSorted := make([]*protocol.Permission, 0, len(perms))
	for p := range perms {
		permsSorted = append(permsSorted, &protocol.Permission{
			Name:     p,
			Internal: internal,
		})
	}

	realmsReturned := make([]*protocol.Realm, 0, len(realmsReturn))
	for _, r := range realmsReturn {
		realmsReturned = append(realmsReturned, &protocol.Realm{
			Name:     r.name,
			Bindings: toNormalizedBindings(permsToPrincipal, indexMap),
			Data:     realmsExpander.realmData(r.name, []*protocol.RealmData{}),
		})
	}

	return &protocol.Realms{
		Permissions: permsSorted,
		Conditions:  allConditions,
		Realms:      realmsReturned,
	}
}

type principalPerms struct {
	principal string
	conds     []uint32
	perms     []uint32
}

func toKey(p *principalPerms) string {
	b := bytes.Buffer{}
	e := gob.NewEncoder(&b)
	err := e.Encode(p)
	if err != nil {
		fmt.Println(`failed gob Encode`, err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

func toEntry(key string) principalPerms {
	m := principalPerms{}
	by, err := base64.StdEncoding.DecodeString(key)
	if err != nil {
		fmt.Println(`failed base64 Decode`, err)
	}
	b := bytes.Buffer{}
	b.Write(by)
	d := gob.NewDecoder(&b)
	err = d.Decode(&m)
	if err != nil {
		fmt.Println(`failed gob Decode`, err)
	}
	return m
}

func toRealmsMap(realmsCfg *realmsconf.RealmsCfg, implicitRootBindings []*realmsconf.Binding) map[string]*realmsconf.Realm {
	realmsMap := map[string]*realmsconf.Realm{}
	root := &realmsconf.Realm{Name: realms.RootRealm}
	if res, ok := realmsMap[realms.RootRealm]; ok {
		root = res
	}
	root.Bindings = append(root.Bindings, implicitRootBindings...)
	realmsMap[realms.RootRealm] = root
	return realmsMap
}

type normalizedStruct struct {
	permsSorted []uint32
	conds       []uint32
	princ       []string
}

func toNormalizedBindings(permsToPrincipal map[string][]string, indexMap map[uint32]uint32) []*protocol.Binding {
	res := []*normalizedStruct{}
	idxSet := IndexSet{}
	for k, principals := range permsToPrincipal {
		obj := toEntry(k)
		principalsCopy := []string{}
		copy(principalsCopy, principals)
		sort.Strings(principalsCopy)
		idxSet.Update(indexSetFromSlice(obj.perms))
		res = append(res, &normalizedStruct{
			permsSorted: idxSet.ToSortedSlice(),
			conds:       obj.conds,
			princ:       principalsCopy,
		})
	}
	bindings := []*protocol.Binding{}

	sliceSortuint := func(sli []uint32, slj []uint32) bool {
		if len(sli) == len(slj) {
			for other, v := range sli {
				if v != slj[other] {
					return v < slj[other]
				}
			}
		}
		return len(sli) < len(slj)
	}

	sliceSortstrings := func(sli []string, slj []string) bool {
		if len(sli) == len(slj) {
			for other, v := range sli {
				if v != slj[other] {
					return v < slj[other]
				}
			}
		}
		return len(sli) < len(slj)
	}

	sort.Slice(res, sortby.Chain{
		func(i, j int) bool { return sliceSortuint(res[i].permsSorted, res[j].permsSorted) },
		func(i, j int) bool { return sliceSortuint(res[i].conds, res[j].conds) },
		func(i, j int) bool { return sliceSortstrings(res[i].princ, res[j].princ) },
	}.Use)

	for _, k := range res {
		bindings = append(bindings, &protocol.Binding{
			Permissions: k.permsSorted,
			Principals:  k.princ,
			Conditions:  k.conds,
		})
	}

	return bindings
}

// GetConfigs fetches the configs concurrently; the
// latest configs from luci-cfg, the stored config meta from datastore.
//
// Errors
//
//	ErrNoConfig -- config is not found
//	annotated error -- for all other errors
func GetConfigs(ctx context.Context) ([]*RealmsCfgRev, []*RealmsCfgRev, error) {
	projects, err := cfgclient.ProjectsWithConfig(ctx, cfgPath(ctx))
	if err != nil {
		return nil, nil, err
	}

	// client to fetch configs
	client := cfgclient.Client(ctx)
	latestRevs := make([]*RealmsCfgRev, len(projects)+1)

	eg, childCtx := errgroup.WithContext(ctx)

	latestMap := realmsMap{
		mu:     &sync.Mutex{},
		cfgMap: make(map[string]*config.Config, len(projects)+1),
	}

	storedMeta := []*model.AuthProjectRealmsMeta{}

	self := func(ctx context.Context) string {
		if cfgPath(ctx) == RealmsDevCfgPath {
			return CriaDev
		}
		return Cria
	}

	// Get Project Metadata configs stored in datastore
	eg.Go(func() error {
		storedMeta, err = model.GetAllAuthProjectRealmsMeta(ctx)
		if err != nil {
			return err
		}
		return nil
	})

	// Get self config i.e. services/chrome-infra-auth/realms.cfg
	eg.Go(func() error {
		return latestMap.getLatestConfig(childCtx, client, self(ctx))
	})

	// Get Project Configs
	for _, project := range projects {
		project := project
		eg.Go(func() error {
			return latestMap.getLatestConfig(childCtx, client, project)
		})
	}

	err = eg.Wait()
	if err != nil {
		return nil, nil, err
	}

	storedRevs := make([]*RealmsCfgRev, len(storedMeta))

	idx := 0
	for projID, cfg := range latestMap.cfgMap {
		latestRevs[idx] = &RealmsCfgRev{
			projectID:    projID,
			configRev:    cfg.Revision,
			configDigest: cfg.ContentHash,
			configBody:   []byte(cfg.Content),
		}
		idx++
	}

	for i, meta := range storedMeta {
		storedRevs[i] = &RealmsCfgRev{
			projectID:    meta.ID,
			configRev:    meta.ConfigRev,
			configDigest: meta.ConfigDigest,
			permsRev:     meta.PermsRev,
		}
	}

	if err != nil {
		return nil, nil, err
	}

	return latestRevs, storedRevs, nil
}

// getLatestConfig fetches the most up to date realms.cfg for a given project, unless
// fetching the config for self, in which case it fetches the service config. The configs are
// written to a map mapping K: project name (string) -> V: *config.Config.
func (r *realmsMap) getLatestConfig(ctx context.Context, client config.Interface, project string) error {
	project, cfgSet, err := r.cfgSet(project)
	if err != nil {
		return err
	}

	cfg, err := client.GetConfig(ctx, cfgSet, cfgPath(ctx), false)
	if err != nil {
		return errors.Annotate(err, "failed to fetch realms.cfg for %s", project).Err()
	}

	r.mu.Lock()
	r.cfgMap[project] = cfg
	r.mu.Unlock()

	return nil
}

// cfgPath is a helper function to know which cfg, depending on dev or prod env.
func cfgPath(ctx context.Context) string {
	if info.IsDevAppServer(ctx) {
		return RealmsDevCfgPath
	}
	return RealmsCfgPath
}

// cfgSet is a helper function to know which configSet to use, this is necessary for
// getting the realms cfg for CrIA or CrIADev since the realms.cfg is stored as
// a service config instead of a project config.
func (r *realmsMap) cfgSet(project string) (string, config.Set, error) {
	if project == Cria || project == CriaDev {
		r.mu.Lock()
		defer r.mu.Unlock()
		if _, ok := r.cfgMap[realms.InternalProject]; ok {
			return "", "", fmt.Errorf("unexpected LUCI Project: %s", realms.InternalProject)
		}
		return realms.InternalProject, config.Set(project), nil
	}

	return project, config.ProjectSet(project), nil
}
