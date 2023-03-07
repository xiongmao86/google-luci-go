package permissions

import (
	"strings"
	"sync"

	"go.chromium.org/luci/auth_service/api/configspb"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/server/auth/service/protocol"
)

type PermissionsDB struct {
	sync.Once

	Rev int64
	// Permissions is a map of permissions str -> realms.Permission
	Permissions map[string]*protocol.Permission
	// Roles is a mapping of RoleName to Role.
	Roles                map[string]*Role
	Attributes           stringset.Set
	ImplicitRootBindings func(string) protocol.Binding
}

type Role struct {
	Name        string
	Permissions []string
}

var _ DB = &PermissionsDB{}

// func PermissionsDBFromTextProto(r io.Reader) (*PermissionsDB, error) {
// 	blob, err := io.ReadAll(r)
// 	if err != nil {
// 		return nil, errors.Annotate(err, "failed to read the file").Err()
// 	}
// 	msg := &PermissionsList{}
// 	if err := proto.UnmarshalText(string(blob), msg); err != nil {
// 		return nil, errors.Annotate(err, "not a valid PermissionsList text proto file").Err()
// 	}
// }

func NewPermissionsDB(permissionscfg *configspb.PermissionsConfig) (*PermissionsDB, error) {
	permissionsDB := &PermissionsDB{}
	for _, role := range permissionscfg.GetRole() {
		permissionsDB.Roles[role.GetName()] = &Role{role.GetName(), role.GetPermissions()}
		for _, perm := range role.GetPermissions() {
			isInternal := strings.HasPrefix(role.GetName(), "role/luci.internal.")
			permissionsDB.Permissions[perm] = &protocol.Permission{
				Name:     perm,
				Internal: isInternal,
			}
		}
	}
	permissionsDB.Attributes = stringset.NewFromSlice(permissionscfg.GetAttribute()...)

}
