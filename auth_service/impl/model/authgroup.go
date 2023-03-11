// Copyright 2023 The LUCI Authors.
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
	"regexp"
	"strings"
	"time"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/sync/parallel"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

// AdminGroup defines a group whose members are allowed to create new groups.
const AdminGroup = "administrators"

var groupName = regexp.MustCompile(`^([a-z\-]+/)?[0-9a-z_\-\.@]{1,100}$`)

// isValidAuthGroupName checks if the given name is a valid auth group name.
func isValidAuthGroupName(name string) bool {
	return groupName.MatchString(name)
}

// isExternalAuthGroupName checks if the given name is a valid external auth group
// name. This also implies that the auth group is not editable.
func isExternalAuthGroupName(name string) bool {
	return strings.Contains(name, "/") && isValidAuthGroupName(name)
}

// makeAuthGroup is a convenience function for creating an AuthGroup with the given ID.
func makeAuthGroup(ctx context.Context, id string) *AuthGroup {
	return &AuthGroup{
		Kind:   "AuthGroup",
		ID:     id,
		Parent: RootKey(ctx),
	}
}

// AuthGroup is a group of identities, the entity id is the group name.
type AuthGroup struct {
	// AuthVersionedEntityMixin is embedded
	// to include modification details related to this entity.
	AuthVersionedEntityMixin

	Kind string `gae:"$kind,AuthGroup"`
	ID   string `gae:"$id"`

	// Parent is RootKey().
	Parent *datastore.Key `gae:"$parent"`

	// Members is the list of members that are explicitly in this group.
	Members []string `gae:"members"`

	// Globs is the list of identity-glob expressions in this group.
	//
	// Example: ('user@example.com').
	Globs []string `gae:"globs"`

	// Nested is the list of nested group names.
	Nested []string `gae:"nested"`

	// Description is a human readable description of this group.
	Description string `gae:"description,noindex"`

	// Owners is the name of the group that owns this group.
	// Owners can modify or delete this group.
	Owners string `gae:"owners"`

	// CreatedTS is the time when this group was created, in UTC.
	CreatedTS time.Time `gae:"created_ts"`

	// CreatedBy is the email of the user who created this group.
	CreatedBy string `gae:"created_by"`
}

// GetAuthGroup gets the AuthGroup with the given id(groupName).
//
// Returns datastore.ErrNoSuchEntity if the group given is not present.
// Returns an annotated error for other errors.
func GetAuthGroup(ctx context.Context, groupName string) (*AuthGroup, error) {
	authGroup := makeAuthGroup(ctx, groupName)

	switch err := datastore.Get(ctx, authGroup); {
	case err == nil:
		return authGroup, nil
	case err == datastore.ErrNoSuchEntity:
		return nil, err
	default:
		return nil, errors.Annotate(err, "error getting AuthGroup").Err()
	}
}

// GetAllAuthGroups returs all the AuthGroups from the datastore.
//
// Returns an annotated error.
func GetAllAuthGroups(ctx context.Context) ([]*AuthGroup, error) {
	query := datastore.NewQuery("AuthGroup").Ancestor(RootKey(ctx))
	var authGroups []*AuthGroup
	err := datastore.GetAll(ctx, query, &authGroups)
	if err != nil {
		return nil, errors.Annotate(err, "error getting all AuthGroup entities").Err()
	}
	return authGroups, nil
}

// validateIdentities validates that all strings in a slice are parseable as valid identities.
func validateIdentities(ids []string) error {
	for _, val := range ids {
		if id, err := identity.MakeIdentity(val); err != nil {
			return err
		} else if id.Kind() == identity.Project {
			// Forbid using project identities in groups.
			// They are not safe to be added to groups until all services that consume
			// AuthDB understand them. Many services do an overzealous validation of
			// AuthDB pushes and totally reject them if AuthDB contains some unrecognized
			// identity kinds.
			return errors.New(`"project:..." identities aren't allowed in groups`)
		}
	}
	return nil
}

// validateGlobs validates that all strings in a slice are parseable as valid identity globs.
func validateGlobs(globs []string) error {
	for _, val := range globs {
		if glob, err := identity.MakeGlob(val); err != nil {
			return err
		} else if glob.Kind() == identity.Project {
			// Forbid using project identities in groups.
			// They are not safe to be added to groups until all services that consume
			// AuthDB understand them. Many services do an overzealous validation of
			// AuthDB pushes and totally reject them if AuthDB contains some unrecognized
			// identity kinds.
			return errors.New(`"project:..." globs aren't allowed in groups`)
		}
	}
	return nil
}

// checkGroupsExist checks that groups with the given names exist in datastore.
// Returns ErrInvalidReference if one or more of the groups do not exist.
func checkGroupsExist(ctx context.Context, groups []string) error {
	if len(groups) == 0 {
		return nil
	}
	keys := make([]*AuthGroup, 0, len(groups))
	for _, id := range groups {
		keys = append(keys, makeAuthGroup(ctx, id))
	}
	refsExists, err := datastore.Exists(ctx, keys)
	if err != nil {
		return errors.Annotate(err, "failed to check existence of referenced groups").Err()
	}
	if !refsExists.All() {
		missingRefs := []string{}
		for i, r := range groups {
			if !refsExists.Get(0, i) {
				missingRefs = append(missingRefs, r)
			}
		}
		return errors.Annotate(ErrInvalidReference, "some referenced groups don't exist: %s", strings.Join(missingRefs, ", ")).Err()
	}
	return nil
}

// indexOf checks whether or not a group in the provided slice has the given name.
func indexOf(groups []*AuthGroup, name string) int {
	for i, g := range groups {
		if g.ID == name {
			return i
		}
	}
	return -1
}

// findGroupDependencyCycle looks for a dependency cycle between nested groups.
// Returns the first such cycle as a list of group names, or a nil slice if
// there is no such cycle.
// It does a depth-first search starting from the specified group and fetching
// all nested groups from Datastore as it goes.
func findGroupDependencyCycle(ctx context.Context, group *AuthGroup) ([]string, error) {
	// Cache of groups that have already been fetched from Datastore.
	groups := map[string]*AuthGroup{group.ID: group}
	// Set of groups that are completely explored (all subtree is traversed).
	visited := stringset.Set{}
	// Stack containing the groups currently being explored.
	// If a cycle is detected, this will contain the cycle.
	stack := []*AuthGroup{}

	var visit func(group *AuthGroup) (bool, error)
	visit = func(group *AuthGroup) (bool, error) {
		// Load nested groups into the cache if they're not already there.
		toFetch := make([]*AuthGroup, 0, len(group.Nested))
		for _, name := range group.Nested {
			if _, ok := groups[name]; !ok {
				toFetch = append(toFetch, makeAuthGroup(ctx, name))
			}
		}
		if err := datastore.Get(ctx, toFetch); err != nil {
			return false, err
		}
		for _, group := range toFetch {
			groups[group.ID] = group
		}

		// Push current group on to the stack.
		stack = append(stack, group)
		// Examine children.
		for _, nested := range group.Nested {
			nestedGroup, ok := groups[nested]
			if !ok {
				// This shouldn't happen, but don't crash just in case.
				return false, errors.New(fmt.Sprintf("group %s not found in cache", nested))
			}
			// Cross edge. Can happen in diamond-like graph, not a cycle.
			if visited.Has(nested) {
				continue
			}
			// Back edge: group references its own ancestor -> cycle.
			if i := indexOf(stack, nested); i > -1 {
				// Add the duplicate group into the stack again before we exit,
				// so it's clear what the cycle is.
				stack = append(stack, stack[i])
				return true, nil
			}
			// Explore subtree.
			cycle, err := visit(nestedGroup)
			if err != nil {
				return false, err
			}
			if cycle {
				return true, nil
			}
		}
		// Pop current group off the stack.
		stack = stack[:len(stack)-1]
		visited.Add(group.ID)

		return false, nil
	}

	cycle, err := visit(group)
	if err != nil {
		return nil, err
	}
	if cycle {
		// If visit returned true, the stack should be non-empty.
		if len(stack) == 0 {
			panic(cycle)
		}
		names := make([]string, len(stack))
		for i, g := range stack {
			names[i] = g.ID
		}
		return names, nil
	}

	return nil, nil
}

// CreateAuthGroup creates a new AuthGroup and writes it to the datastore.
// Only the following fields will be read from the input:
// ID, Description, Owners, Members, Globs, Nested.
func CreateAuthGroup(ctx context.Context, group *AuthGroup) (*AuthGroup, error) {
	// Check the supplied group name is valid, and not an external group.
	if !isValidAuthGroupName(group.ID) || isExternalAuthGroupName(group.ID) {
		return nil, ErrInvalidName
	}

	// Check that the supplied members and globs are well-formed.
	if err := validateIdentities(group.Members); err != nil {
		return nil, errors.Annotate(ErrInvalidIdentity, "%s", err).Err()
	}
	if err := validateGlobs(group.Globs); err != nil {
		return nil, errors.Annotate(ErrInvalidIdentity, "%s", err).Err()
	}

	// Construct a new group so that we don't modify the input.
	newGroup := makeAuthGroup(ctx, group.ID)

	// The rest of the validation checks interact with the datastore, so run inside a transaction.
	err := runAuthDBChange(ctx, func(ctx context.Context, commitEntity commitAuthEntity) error {
		// Check the group doesn't already exist.
		exists, err := datastore.Exists(ctx, newGroup)
		if err != nil {
			return errors.Annotate(err, "failed to check whether group name already exists").Err()
		}
		if exists.Get(0) {
			return ErrAlreadyExists
		}

		// Copy in all user-settable fields.
		newGroup.Description = group.Description
		newGroup.Owners = group.Owners
		newGroup.Members = group.Members
		newGroup.Globs = group.Globs
		newGroup.Nested = group.Nested

		// Check that all referenced groups (owning group, nested groups) exist.
		// It is ok for a new group to have itself as owner.
		if newGroup.Owners == "" {
			newGroup.Owners = AdminGroup
		}
		toCheck := newGroup.Nested
		if newGroup.Owners != newGroup.ID {
			toCheck = append(toCheck, newGroup.Owners)
		}
		if err := checkGroupsExist(ctx, toCheck); err != nil {
			return err
		}

		creator := auth.CurrentIdentity(ctx)
		createdTS := clock.Now(ctx).UTC()
		newGroup.CreatedTS = createdTS
		newGroup.CreatedBy = string(creator)

		// Commit the group. This adds last-modified data on the group,
		// increments the AuthDB revision, automatically creates a historical
		// version, and triggers replication.
		return commitEntity(newGroup, createdTS, creator, false)
	})
	if err != nil {
		return nil, err
	}
	return newGroup, nil
}

// findGroupsWithFieldEq queries Datastore for the names of all groups where the
// given field has at least one value equal to val.
func findGroupsWithFieldEq(ctx context.Context, field string, val string) ([]string, error) {
	q := datastore.NewQuery("AuthGroup").Ancestor(RootKey(ctx)).Eq(field, val)
	var groups []*AuthGroup
	if err := datastore.GetAll(ctx, q, &groups); err != nil {
		return nil, err
	}
	names := make([]string, len(groups))
	for i, group := range groups {
		names[i] = group.ID
	}
	return names, nil
}

// findReferencingGroups finds groups that reference the specified group as nested group or owner.
//
// Used to verify that group is safe to delete, i.e. no other group is depending on it.
//
// Returns a set of names of referencing groups.
// May include the original group if it referenced itself.
func findReferencingGroups(ctx context.Context, groupName string) (stringset.Set, error) {
	var nestingGroups []string
	var ownedGroups []string
	err := parallel.FanOutIn(func(work chan<- func() error) {
		work <- func() (err error) {
			nestingGroups, err = findGroupsWithFieldEq(ctx, "nested", groupName)
			return
		}
		work <- func() (err error) {
			ownedGroups, err = findGroupsWithFieldEq(ctx, "owners", groupName)
			return
		}
	})
	if err != nil {
		return nil, errors.Annotate(err, "error fetching referencing groups").Err()
	}
	names := stringset.New(len(nestingGroups) + len(ownedGroups))
	names.AddAll(nestingGroups)
	names.AddAll(ownedGroups)
	return names, nil
}

// UpdateAuthGroup updates the given auth group.
// The ID of the AuthGroup is used to determine which group to update.
// The field mask determines which fields of the AuthGroup will be updated.
// If the field mask is nil, all fields will be updated.
//
// Possible errors:
//
//	ErrInvalidArgument if the field mask provided is invalid.
//	ErrInvalidIdentity if any identities or globs specified in the update are invalid.
//	datastore.ErrNoSuchEntity if the specified group does not exist.
//	ErrPermissionDenied if the caller is not allowed to update the group.
//	ErrConcurrentModification if the provided etag is not up-to-date.
//	Annotated error for other errors.
func UpdateAuthGroup(ctx context.Context, groupUpdate *AuthGroup, updateMask *fieldmaskpb.FieldMask, etag string) (*AuthGroup, error) {
	// A nil updateMask means we should update all fields.
	// If updateable fields are added to AuthGroup in future, they need to be
	// added to the below list.
	if updateMask == nil {
		updateMask = &fieldmaskpb.FieldMask{
			Paths: []string{
				"members",
				"globs",
				"nested",
				"description",
				"owners",
			},
		}
	}

	// External groups cannot be manually updated.
	if isExternalAuthGroupName(groupUpdate.ID) {
		return nil, errors.Annotate(ErrPermissionDenied, "cannot update external group").Err()
	}

	// Do some preliminary validation before entering the Datastore transaction.
	for _, field := range updateMask.GetPaths() {
		switch field {
		case "members":
			// Check that the supplied members are well-formed.
			if err := validateIdentities(groupUpdate.Members); err != nil {
				return nil, errors.Annotate(ErrInvalidIdentity, "%s", err).Err()
			}
		case "globs":
			// Check that the supplied globs are well-formed.
			if err := validateGlobs(groupUpdate.Globs); err != nil {
				return nil, errors.Annotate(ErrInvalidIdentity, "%s", err).Err()
			}
		}
	}

	var authGroup *AuthGroup
	err := runAuthDBChange(ctx, func(ctx context.Context, commitEntity commitAuthEntity) error {
		var err error
		// Fetch the group and check the user is an admin or a group owner.
		authGroup, err = GetAuthGroup(ctx, groupUpdate.ID)
		if err != nil {
			return err
		}
		ok, err := auth.IsMember(ctx, AdminGroup, authGroup.Owners)
		if err != nil {
			return errors.Annotate(err, "permission check failed").Err()
		}
		if !ok {
			return ErrPermissionDenied
		}

		// Verify etag (if provided) to protect against concurrent modifications.
		if etag != "" && authGroup.etag() != etag {
			return errors.Annotate(ErrConcurrentModification, "group %q was updated by someone else", groupName).Err()
		}

		// Update fields according to the mask.
		for _, field := range updateMask.GetPaths() {
			switch field {
			case "members":
				authGroup.Members = groupUpdate.Members
			case "globs":
				authGroup.Globs = groupUpdate.Globs
			case "nested":
				// Check that any new groups being added exist.
				addingNestedGroups := stringset.NewFromSlice(groupUpdate.Nested...)
				addingNestedGroups.DelAll(authGroup.Nested)
				if err := checkGroupsExist(ctx, addingNestedGroups.ToSlice()); err != nil {
					return err
				}
				authGroup.Nested = groupUpdate.Nested

				// Check for group dependency cycles given the new nested groups.
				if cycle, err := findGroupDependencyCycle(ctx, authGroup); err != nil {
					return err
				} else if cycle != nil {
					cycleStr := strings.Join(cycle, " -> ")
					return errors.Annotate(ErrCyclicDependency, "groups can not have cyclic dependencies: %s.", cycleStr).Err()
				}
			case "description":
				authGroup.Description = groupUpdate.Description
			case "owners":
				newOwners := groupUpdate.Owners
				if newOwners == authGroup.Owners {
					continue
				}
				if newOwners == "" {
					newOwners = AdminGroup
				}
				// Check the new owners group exists.
				// No need to do this if the group owns itself.
				if newOwners != authGroup.ID {
					if err := checkGroupsExist(ctx, []string{newOwners}); err != nil {
						return err
					}
				}
				authGroup.Owners = newOwners
			default:
				return errors.Annotate(ErrInvalidArgument, "unknown field: %s", field).Err()
			}
		}

		// Commit the update.
		return commitEntity(authGroup, clock.Now(ctx).UTC(), auth.CurrentIdentity(ctx), false)
	})
	if err != nil {
		return nil, err
	}
	return authGroup, nil
}

// DeleteAuthGroup deletes the specified auth group.
//
// Possible errors:
//
//	datastore.ErrNoSuchEntity if the specified group does not exist.
//	ErrPermissionDenied if the caller is not allowed to delete the group.
//	ErrConcurrentModification if the provided etag is not up-to-date.
//	ErrReferencedEntity if the group is referenced by another group.
//	Annotated error for other errors.
func DeleteAuthGroup(ctx context.Context, groupName string, etag string) error {
	// Disallow deletion of the admin group.
	if groupName == AdminGroup {
		return ErrPermissionDenied
	}

	// External groups cannot be manually deleted.
	if isExternalAuthGroupName(groupName) {
		return errors.Annotate(ErrPermissionDenied, "cannot delete external group").Err()
	}

	return runAuthDBChange(ctx, func(ctx context.Context, commitEntity commitAuthEntity) error {
		// Fetch the group and check the user is an admin or a group owner.
		authGroup, err := GetAuthGroup(ctx, groupName)
		if err != nil {
			return err
		}
		ok, err := auth.IsMember(ctx, AdminGroup, authGroup.Owners)
		if err != nil {
			return errors.Annotate(err, "permission check failed").Err()
		}
		if !ok {
			return ErrPermissionDenied
		}

		// Verify etag (if provided) to protect against concurrent modifications.
		if etag != "" && authGroup.etag() != etag {
			return errors.Annotate(ErrConcurrentModification, "group %q was updated by someone else", groupName).Err()
		}

		// Check that the group is not referenced from elsewhere.
		referencingGroups, err := findReferencingGroups(ctx, groupName)
		if err != nil {
			return errors.Annotate(err, "failed to check referencing groups").Err()
		}
		// It's okay to delete a group that references itself.
		referencingGroups.Del(groupName)
		if len(referencingGroups) > 0 {
			groupsStr := strings.Join(referencingGroups.ToSortedSlice(), ", ")
			return errors.Annotate(ErrReferencedEntity, "this group is referenced by other groups: [%s]", groupsStr).Err()
		}

		// Delete the group.
		return commitEntity(authGroup, clock.Now(ctx).UTC(), auth.CurrentIdentity(ctx), true)
	})
}
