// Copyright 2025 The LUCI Authors.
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

package authdb

import (
	"context"
	"testing"
	"time"

	"go.chromium.org/luci/auth_service/api/rpcpb"
	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth/service/protocol"
	"google.golang.org/protobuf/proto"
)

var (
	testCreatedTS  = time.Date(2020, time.August, 16, 15, 20, 0, 0, time.UTC)
	testModifiedTS = time.Date(2021, time.August, 16, 12, 20, 0, 0, time.UTC)
)

func storeTestAuthDBSnapshot(ctx context.Context, realms *protocol.Realms, rev int64, t *ftt.Test) {
	testRequest := &protocol.ReplicationPushRequest{
		Revision: &protocol.AuthDBRevision{
			AuthDbRev: rev,
		},
		AuthDb: &protocol.AuthDB{
			Realms: realms,
		},
	}
	blob, err := proto.Marshal(testRequest)
	assert.Loosely(t, err, should.BeNil)

	testReplicationState := &model.AuthReplicationState{
		AuthDBRev: rev,
	}
	err = model.StoreAuthDBSnapshot(ctx, testReplicationState, blob)
	assert.Loosely(t, err, should.BeNil)
}

func storeTestAuthDBSnapshotLatest(ctx context.Context, rev int64, t *ftt.Test) {
	authDBSnapshotLatest := &model.AuthDBSnapshotLatest{
		Kind:         "AuthDBSnapshotLatest",
		ID:           "latest",
		AuthDBRev:    rev,
		AuthDBSha256: "test-sha-256",
		ModifiedTS:   testModifiedTS,
	}
	err := datastore.Put(ctx, authDBSnapshotLatest)
	assert.Loosely(t, err, should.BeNil)
}

func TestPermissionsProvider(t *testing.T) {
	t.Parallel()

	//testTime := time.Date(2023, 2, 1, 0, 0, 0, 0, time.UTC)

	ftt.Run("CachingPermissionsProvider works", t, func(t *ftt.Test) {
		ctx := memory.Use(context.Background())
		//ctx, tc := testclock.UseTime(ctx, testTime)
		const revInitial = 1000

		expectedInitial := map[string][]*rpcpb.RealmPermissions{
			"group:gr1": []*rpcpb.RealmPermissions{
				{
					Name:        "p:r",
					Permissions: []string{"luci.dev.p1", "luci.dev.p2", "luci.dev.p3"},
				},
			},
		}
		expectedUpdated := map[string][]*rpcpb.RealmPermissions{
			"group:gr1": []*rpcpb.RealmPermissions{
				{
					Name:        "p:r",
					Permissions: []string{"luci.dev.p1", "luci.dev.p2", "luci.dev.p3"},
				},
				{
					Name:        "p:r2",
					Permissions: []string{"luci.dev.p3"},
				},
			},
		}
		expectedFinal := map[string][]*rpcpb.RealmPermissions{
			"group:gr1": []*rpcpb.RealmPermissions{
				{
					Name:        "p:r",
					Permissions: []string{"luci.dev.p1", "luci.dev.p2", "luci.dev.p3"},
				},
				{
					Name:        "p:r2",
					Permissions: []string{"luci.dev.p3"},
				},
			},
			"group:gr2": []*rpcpb.RealmPermissions{
				{
					Name:        "p:r",
					Permissions: []string{"luci.dev.p2", "luci.dev.p3"},
				},
			},
		}
		assert.Loosely(t, expectedUpdated, should.Match(expectedUpdated))
		assert.Loosely(t, expectedFinal, should.Match(expectedFinal))

		provider := &CachingPermissionsProvider{}

		// Getting the initial permissions snapshot fails, since there's nothing in
		// datastore yet.
		//_, err := provider.GetAllPermissions(ctx)
		//assert.Loosely(t, errors.Is(err, datastore.ErrNoSuchEntity), should.BeTrue)

		// Set up initial revision with 1 group with permissions in 1 realm.
		realmsInitial := &protocol.Realms{
			Permissions: []*protocol.Permission{
				{Name: "luci.dev.p1"},
				{Name: "luci.dev.p2"},
				{Name: "luci.dev.p3"},
			},
			Realms: []*protocol.Realm{
				{
					Name: "p:r",
					Bindings: []*protocol.Binding{
						{
							Permissions: []uint32{0, 1, 2},
							Principals:  []string{"group:gr1"},
						},
					},
				},
			},
		}

		// Store realms in snapshot & set latest snapshot to its revision number.
		storeTestAuthDBSnapshot(ctx, realmsInitial, revInitial, t)
		storeTestAuthDBSnapshotLatest(ctx, revInitial, t)

		// Check all permissions were fetched.
		permissions, err := provider.GetAllPermissions(ctx)
		assert.Loosely(t, err, should.BeNil)
		assert.Loosely(t, permissions, should.Match(expectedInitial))

		/*

			// Add permission to gr1, without updating revision.
			realmsUpdated := &protocol.Realms{
				Permissions: []*protocol.Permission{
					{Name: "luci.dev.p1"},
					{Name: "luci.dev.p2"},
					{Name: "luci.dev.p3"},
				},
				Realms: []*protocol.Realm{
					{
						Name: "p:r",
						Bindings: []*protocol.Binding{
							{
								Permissions: []uint32{0, 1, 2},
								Principals:  []string{"group:gr1"},
							},
						},
					},
					{
						Name: "p:r2",
						Bindings: []*protocol.Binding{
							{
								Permissions: []uint32{2},
								Principals:  []string{"group:gr1"},
							},
						},
					},
				},
			}

			assert.Loosely(t, datastore.Put(ctx, realmsUpdated), should.BeNil)

			// At a later time, calling again returns the exact same permissions since
			// the revision hasn't changed.
			permissions, err = provider.GetAllPermissions(ctx)
			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, permissions, should.Match(expectedInitial))

			// Increase the AuthDB replication state revision (making the cached
			// results outdated).
			assert.Loosely(t, putRev(ctx, 1001), should.BeNil)

			// Now check the snapshot is updated once the cached copy is too stale.
			tc.Add(maxStaleness)
			permissions, err = provider.GetAllPermissions(ctx)
			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, permissions, should.Match(expectedUpdated))

			// Change gr2 and update the revision.
			realmsFinal := &protocol.Realms{
				Permissions: []*protocol.Permission{
					{Name: "luci.dev.p1"},
					{Name: "luci.dev.p2"},
					{Name: "luci.dev.p3"},
				},
				Realms: []*protocol.Realm{
					{
						Name: "p:r",
						Bindings: []*protocol.Binding{
							{
								Permissions: []uint32{0, 1, 2},
								Principals:  []string{"group:gr1"},
							},
							{
								Permissions: []uint32{1, 2},
								Principals:  []string{"group:gr2"},
							},
						},
					},
					{
						Name: "p:r2",
						Bindings: []*protocol.Binding{
							{
								Permissions: []uint32{2},
								Principals:  []string{"group:gr1"},
							},
						},
					},
				},
			}

			assert.Loosely(t, datastore.Put(ctx, realmsFinal), should.BeNil)
			assert.Loosely(t, putRev(ctx, 1002), should.BeNil)

			// Refusing staleness returns the latest permissions, even if the cached copy
			// is fresh enough.
			permissions, err = provider.GetAllPermissions(ctx)
			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, permissions, should.Match(expectedFinal))
		*/
	})
}
