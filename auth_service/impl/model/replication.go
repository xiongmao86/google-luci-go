// Copyright 2022 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package model

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/auth_service/api/taskspb"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/auth/service/protocol"
	"go.chromium.org/luci/server/tq"
)

// RealmsAPIVersion is the currently acceptable version of Realms API.
// See api_version in realms.proto.
const RealmsAPIVersion = 1

// EnqueueReplicationTask adds a ReplicationTask task to the cloud task
// queue.
func EnqueueReplicationTask(ctx context.Context, authdbrev int64) error {
	if authdbrev < 0 {
		return errors.New("negative revision numbers are not allowed")
	}
	logging.Infof(ctx, "enqueuing %d", authdbrev)
	return tq.AddTask(ctx, &tq.Task{
		Payload: &taskspb.ReplicationTask{AuthDbRev: authdbrev},
		Title:   fmt.Sprintf("authdb-rev-%d", authdbrev),
	})
}

func handleReplicationTask(ctx context.Context, task *taskspb.ReplicationTask) error {
	// TODO(crbug/1376603): Implement.
	return nil
}

type ConditionsSet struct {
	All          []*protocol.Condition
	indexMapping map[string]uint32
}

// conditionKey generates a key by serializing a protocol.Condition.
func conditionKey(cond *protocol.Condition) string {
	key, err := proto.Marshal(cond)
	if err != nil {
		return ""
	}
	return string(key)
}

func (cs *ConditionsSet) addCond(cond *protocol.Condition) {
	condKey := conditionKey(cond)
	if _, ok := cs.indexMapping[condKey]; ok {
		// duplicate condition; no need to add it.
		return
	}

	cs.indexMapping[condKey] = uint32(len(cs.All))
	cs.All = append(cs.All, cond)
}

func (cs *ConditionsSet) relabel(localConds []*protocol.Condition, localIndices []uint32) []uint32 {
	globalIndices := make([]uint32, len(localIndices))
	for i, localIndex := range localIndices {
		globalIndices[i] = cs.indexMapping[conditionKey(localConds[localIndex])]
	}
	sortIndices(globalIndices)
	return globalIndices
}

func MergeRealms(realmsGlobals *AuthRealmsGlobals, allAuthProjectRealms []*AuthProjectRealms) (*protocol.Realms, error) {
	result := &protocol.Realms{
		ApiVersion: RealmsAPIVersion,
	}

	var permissions []*protocol.Permission
	if realmsGlobals != nil && realmsGlobals.PermissionsList != nil {
		permissions = realmsGlobals.PermissionsList.GetPermissions()
	}
	result.Permissions = permissions

	// Permission name -> its index in the merged realms' permissions.
	globalPermIndex := make(map[string]int, len(permissions))
	for i, p := range permissions {
		globalPermIndex[p.GetName()] = i
	}

	projectIDs := make([]string, len(allAuthProjectRealms))
	realmsByProject := make(map[string]*protocol.Realms, len(allAuthProjectRealms))
	for i, authProjectRealms := range allAuthProjectRealms {
		projectRealms := &protocol.Realms{}
		if err := proto.Unmarshal(authProjectRealms.Realms, projectRealms); err != nil {
			return nil, err
		}
		projectIDs[i] = authProjectRealms.ID
		realmsByProject[authProjectRealms.ID] = projectRealms
	}
	sort.Strings(projectIDs)

	// Make the set of conditions across all projects.
	condsSet := &ConditionsSet{
		All:          []*protocol.Condition{},
		indexMapping: make(map[string]uint32),
	}
	for _, projectID := range projectIDs {
		for _, cond := range realmsByProject[projectID].Conditions {
			condsSet.addCond(cond)
		}
	}
	result.Conditions = condsSet.All

	for _, projectID := range projectIDs {
		expectedPrefix := fmt.Sprintf("%s:", projectID)
		projectRealms := realmsByProject[projectID]

		// Map the permission index in the project realms to the
		// permission index in the merged realms.
		oldToNewPermIndex := make([]int, len(projectRealms.Permissions))
		for oldIndex, perm := range projectRealms.Permissions {
			newIndex, ok := globalPermIndex[perm.GetName()]
			if !ok {
				newIndex = -1
			}
			oldToNewPermIndex[oldIndex] = newIndex
		}

		// Visit all bindings in all realms.
		for _, oldRealm := range projectRealms.Realms {
			realmName := oldRealm.GetName()
			if !strings.HasPrefix(realmName, expectedPrefix) {
				return nil, fmt.Errorf(
					"project '%s' has realm with incorrectly prefixed name '%s'",
					projectID, realmName)
			}

			newBindings := []*protocol.Binding{}
			for _, oldBinding := range oldRealm.Bindings {
				permIndices := []uint32{}
				for _, oldIndex := range oldBinding.Permissions {
					newIndex := oldToNewPermIndex[oldIndex]
					if newIndex >= 0 {
						permIndices = append(permIndices, uint32(newIndex))
					}
				}
				sortIndices(permIndices)
				if len(permIndices) > 0 {
					newBinding := &protocol.Binding{
						Permissions: permIndices,
						Conditions:  condsSet.relabel(projectRealms.Conditions, oldBinding.Conditions),
						Principals:  oldBinding.Principals,
					}
					newBindings = append(newBindings, newBinding)
				}
			}
			sortBindings(newBindings)

			newRealm := &protocol.Realm{
				Name:     realmName,
				Bindings: newBindings,
				Data:     oldRealm.GetData(),
			}
			result.Realms = append(result.Realms, newRealm)
		}
	}

	return result, nil
}

func sortIndices(indices []uint32) {
	sort.Slice(indices, func(i, j int) bool {
		return indices[i] < indices[j]
	})
}

func sortBindings(bindings []*protocol.Binding) {
	sort.Slice(bindings, func(i, j int) bool {
		a := bindings[i]
		b := bindings[j]

		// Compare permissions.
		if len(a.Permissions) < len(b.Permissions) {
			return true
		}
		if len(a.Permissions) > len(b.Permissions) {
			return false
		}
		for index := 0; index < len(a.Permissions); index++ {
			if a.Permissions[index] < b.Permissions[index] {
				return true
			}
		}
		// Permissions are equal.

		// Compare conditions.
		if len(a.Conditions) < len(b.Conditions) {
			return true
		}
		if len(a.Conditions) > len(b.Conditions) {
			return false
		}
		for index := 0; index < len(a.Conditions); index++ {
			if a.Conditions[index] < b.Conditions[index] {
				return true
			}
		}
		// Conditions are equal.

		// Compare principals.
		if len(a.Principals) < len(b.Principals) {
			return true
		}
		if len(a.Principals) > len(b.Principals) {
			return false
		}
		for index := 0; index < len(a.Principals); index++ {
			if a.Principals[index] < b.Principals[index] {
				return true
			}
		}
		// Principals are equal.

		return false
	})
}
