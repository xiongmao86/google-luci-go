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
package testsupport

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	. "go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth/service/protocol"
	"google.golang.org/protobuf/proto"
)

var (
	TestCreatedTS  = time.Date(2020, time.August, 16, 15, 20, 0, 0, time.UTC)
	TestModifiedTS = time.Date(2021, time.August, 16, 12, 20, 0, 0, time.UTC)
)

func TestAuthVersionedEntityMixin() AuthVersionedEntityMixin {
	return AuthVersionedEntityMixin{
		ModifiedTS:    TestModifiedTS,
		ModifiedBy:    "user:test-modifier@example.com",
		AuthDBRev:     1337,
		AuthDBPrevRev: 1336,
	}
}

func TestAuthGroup(ctx context.Context, name string) *AuthGroup {
	members := []string{
		fmt.Sprintf("user:%s-m1@example.com", name),
		fmt.Sprintf("user:%s-m2@example.com", name),
	}
	return &AuthGroup{
		Kind:                     "AuthGroup",
		ID:                       name,
		Parent:                   RootKey(ctx),
		AuthVersionedEntityMixin: TestAuthVersionedEntityMixin(),
		Members:                  members,
		Globs:                    []string{"user:*@example.com"},
		Nested:                   []string{"nested-" + name},
		Description:              fmt.Sprintf("This is a test auth group %q.", name),
		Owners:                   "owners-" + name,
		CreatedTS:                TestCreatedTS,
		CreatedBy:                "user:test-creator@example.com",
	}
}

func TestAuthReplicationState(ctx context.Context, rev int64) *AuthReplicationState {
	return &AuthReplicationState{
		Kind:       "AuthReplicationState",
		ID:         "self",
		Parent:     RootKey(ctx),
		AuthDBRev:  rev,
		ModifiedTS: TestModifiedTS,
		PrimaryID:  "test-primary-id",
	}
}

func TestAuthGlobalConfig(ctx context.Context) *AuthGlobalConfig {
	return &AuthGlobalConfig{
		Kind:                     "AuthGlobalConfig",
		ID:                       "root",
		AuthVersionedEntityMixin: TestAuthVersionedEntityMixin(),
		OAuthClientID:            "test-client-id",
		OAuthAdditionalClientIDs: []string{
			"additional-client-id-0",
			"additional-client-id-1",
		},
		OAuthClientSecret: "test-client-secret",
		TokenServerURL:    "https://token-server.example.com",
		SecurityConfig:    TestSecurityConfigBlob(),
	}
}

func TestSecurityConfig() *protocol.SecurityConfig {
	return &protocol.SecurityConfig{
		InternalServiceRegexp: []string{`.*\.example.com`},
	}
}

func TestSecurityConfigBlob() []byte {
	blob, err := proto.Marshal(TestSecurityConfig())
	if err != nil {
		panic(err)
	}
	return blob
}

func TestIPAllowlist(ctx context.Context, name string, subnets []string) *AuthIPAllowlist {
	if subnets == nil {
		subnets = []string{
			"127.0.0.1/10",
			"127.0.0.1/20",
		}
	}
	return &AuthIPAllowlist{
		Kind:                     "AuthIPWhitelist",
		ID:                       name,
		Parent:                   RootKey(ctx),
		AuthVersionedEntityMixin: TestAuthVersionedEntityMixin(),
		Subnets:                  subnets,
		Description:              fmt.Sprintf("This is a test AuthIPAllowlist %q.", name),
		CreatedTS:                TestCreatedTS,
		CreatedBy:                "user:test-creator@example.com",
	}
}

func TestAuthDBSnapshot(ctx context.Context, rev int64) *AuthDBSnapshot {
	return &AuthDBSnapshot{
		Kind:           "AuthDBSnapshot",
		ID:             rev,
		AuthDBDeflated: []byte("test-db-deflated"),
		AuthDBSha256:   "test-sha-256",
		CreatedTS:      TestCreatedTS,
	}
}

func TestAuthRealmsGlobals(ctx context.Context) *AuthRealmsGlobals {
	return &AuthRealmsGlobals{
		AuthVersionedEntityMixin: TestAuthVersionedEntityMixin(),
		Kind:                     "AuthRealmsGlobals",
		ID:                       "globals",
		Parent:                   RootKey(ctx),
	}
}

func TestAuthProjectRealms(ctx context.Context, projectName string) *AuthProjectRealms {
	return &AuthProjectRealms{
		AuthVersionedEntityMixin: TestAuthVersionedEntityMixin(),
		Kind:                     "AuthProjectRealms",
		ID:                       projectName,
		Parent:                   RootKey(ctx),
	}
}

func TestAuthDBSnapshotSharded(ctx context.Context, rev int64, shardCount int) (*AuthDBSnapshot, []byte, error) {
	snapshot := &AuthDBSnapshot{
		Kind:         "AuthDBSnapshot",
		ID:           rev,
		ShardIDs:     make([]string, 0, shardCount),
		AuthDBSha256: "test-sha-256",
		CreatedTS:    TestCreatedTS,
	}

	var expectedBlob []byte

	for i := 0; i < shardCount; i++ {
		blobShard := []byte(fmt.Sprintf("test-authdb-shard-%v", i))
		expectedBlob = append(expectedBlob, blobShard...)
		hash := sha256.Sum256(blobShard)
		shardID := fmt.Sprintf("%v:%s", rev, hash)
		shard := &AuthDBShard{
			Kind: "AuthDBShard",
			ID:   shardID,
			Blob: blobShard,
		}
		if err := datastore.Put(ctx, shard); err != nil {
			return nil, nil, err
		}
		snapshot.ShardIDs = append(snapshot.ShardIDs, shardID)
	}
	return snapshot, expectedBlob, nil
}

// emptyAuthGroup creates a new AuthGroup, that owns itself, with no members.
func EmptyAuthGroup(ctx context.Context, name string) *AuthGroup {
	return &AuthGroup{
		Kind:   "AuthGroup",
		ID:     name,
		Parent: RootKey(ctx),
		AuthVersionedEntityMixin: AuthVersionedEntityMixin{
			ModifiedTS:    TestModifiedTS,
			ModifiedBy:    "user:test-modifier@example.com",
			AuthDBRev:     1,
			AuthDBPrevRev: 0,
		},
		Description: fmt.Sprintf("This is a test auth group %q.", name),
		Owners:      name,
		CreatedTS:   TestCreatedTS,
		CreatedBy:   "user:test-creator@example.com",
	}
}

func GetAllDatastoreEntities(ctx context.Context, entityKind string, parent *datastore.Key) ([]datastore.PropertyMap, error) {
	query := datastore.NewQuery(entityKind).Ancestor(parent)
	var entities []datastore.PropertyMap
	err := datastore.GetAll(ctx, query, &entities)
	return entities, err
}

func GetProp(pm datastore.PropertyMap, key string) any {
	pd := pm[key]
	if pd == nil {
		return nil
	}
	switch v := pd.(type) {
	case datastore.Property:
		return v.Value()
	default:
		panic("getProp only supports single property values. Try getStringSliceProp() instead")
	}
}

// isPropIndexed returns true if any property with the given key is indexed.
func IsPropIndexed(pm datastore.PropertyMap, key string) bool {
	ps := pm.Slice(key)
	for _, p := range ps {
		if p.IndexSetting() != datastore.NoIndex {
			return true
		}
	}
	return false
}

func GetDatastoreKey(pm datastore.PropertyMap) *datastore.Key {
	return GetProp(pm, "$key").(*datastore.Key)
}

func GetStringProp(pm datastore.PropertyMap, key string) string {
	return GetProp(pm, key).(string)
}

func GetBoolProp(pm datastore.PropertyMap, key string) bool {
	return GetProp(pm, key).(bool)
}

func GetInt64Prop(pm datastore.PropertyMap, key string) int64 {
	return GetProp(pm, key).(int64)
}

func GetTimeProp(pm datastore.PropertyMap, key string) time.Time {
	return GetProp(pm, key).(time.Time)
}

func GetStringSliceProp(pm datastore.PropertyMap, key string) []string {
	vals := []string{}
	ps := pm.Slice(key)
	if ps == nil {
		return nil
	}
	for _, p := range ps {
		vals = append(vals, p.Value().(string))
	}
	return vals
}

func GetByteSliceProp(pm datastore.PropertyMap, key string) []byte {
	return GetProp(pm, key).([]byte)
}
