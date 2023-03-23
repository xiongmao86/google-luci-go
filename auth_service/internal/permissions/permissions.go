package permissions

import (
	"fmt"
	sync "sync"

	"go.chromium.org/luci/auth_service/api/configspb"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/proto/realms"
	protocol "go.chromium.org/luci/server/auth/service/protocol"
)

type PermissionsDB struct {
	sync.Once

	rev int64
	// Permissions is a map of permissions str -> realms.Permission
	permissions map[string]*protocol.Permission
	// Roles is a mapping of RoleName to Role.
	Roles      map[string]*Role
	attributes stringset.Set
	// func(projID) -> []*protocol.Binding
	ImplicitRootBindings func(string) []*realms.Binding
}

type Role struct {
	Name        string
	Permissions []string
}

func NewPermissionsDB(permissionscfg *configspb.PermissionsConfig) (*PermissionsDB, error) {
	permissionsDB := &PermissionsDB{
		permissions: make(map[string]*protocol.Permission),
		Roles:       make(map[string]*Role),
	}
	// TODO: Change to actual rev
	permissionsDB.rev = 123
	for _, role := range permissionscfg.GetRole() {

		permissionsDB.Roles[role.GetName()] = &Role{role.GetName(), make([]string, len(role.GetPermissions()))}
		for idx, perm := range role.GetPermissions() {
			permissionsDB.permissions[perm.GetName()] = perm
			permissionsDB.Roles[role.GetName()].Permissions[idx] = perm.GetName()
		}
	}

	// Expand includes after all values in map
	for _, role := range permissionscfg.GetRole() {
		for _, inc := range role.GetIncludes() {
			permissionsDB.Roles[role.GetName()].Permissions = append(
				permissionsDB.Roles[role.GetName()].Permissions, permissionsDB.Roles[inc].Permissions...)
		}
	}
	permissionsDB.attributes = stringset.NewFromSlice(permissionscfg.GetAttribute()...)
	permissionsDB.ImplicitRootBindings = func(projID string) []*realms.Binding {
		return []*realms.Binding{
			{
				Role:       "role/luci.internal.system",
				Principals: []string{fmt.Sprintf("project:%s", projID)},
			},
			{
				Role:       "role/luci.internal.buildbucket.reader",
				Principals: []string{"group:buildbucket-internal-readers"},
			},
			{
				Role:       "role/luci.internal.resultdb.reader",
				Principals: []string{"group:resultdb-internal-readers"},
			},
		}
	}
	return permissionsDB, nil
}
