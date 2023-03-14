// Copyright 2021 The LUCI Authors.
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

package model_test

import (
	"context"
	"fmt"
	"testing"

	"go.chromium.org/luci/auth_service/api/configspb"
	"go.chromium.org/luci/auth_service/api/taskspb"
	"go.chromium.org/luci/auth_service/impl/info"
	"go.chromium.org/luci/gae/filter/txndefer"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"
	"go.chromium.org/luci/server/auth/service/protocol"
	"go.chromium.org/luci/server/tq"
	"go.chromium.org/luci/server/tq/tqtesting"
	"google.golang.org/protobuf/proto"

	. "github.com/smartystreets/goconvey/convey"
	ts "go.chromium.org/luci/auth_service/testsupport"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/clock/testclock"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestingGetReplicationState(t *testing.T) {
	t.Parallel()

	Convey("Testing GetReplicationState", t, func() {
		ctx := memory.Use(context.Background())

		state := ts.TestAuthReplicationState(ctx, 12345)

		_, err := GetReplicationState(ctx)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		So(datastore.Put(ctx, state), ShouldBeNil)

		actual, err := GetReplicationState(ctx)
		So(err, ShouldBeNil)
		So(actual, ShouldResemble, state)
	})
}

func TestingGetAuthIPAllowlist(t *testing.T) {
	t.Parallel()

	Convey("Testing GetAuthIPAllowlist", t, func() {
		ctx := memory.Use(context.Background())

		authIPAllowlist := ts.TestIPAllowlist(ctx, "test-auth-ip-allowlist-1", []string{
			"123.456.789.101/24",
			"123.456.789.112/24",
		})

		_, err := GetAuthIPAllowlist(ctx, "test-auth-ip-allowlist-1")
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		So(datastore.Put(ctx, authIPAllowlist), ShouldBeNil)

		actual, err := GetAuthIPAllowlist(ctx, "test-auth-ip-allowlist-1")
		So(err, ShouldBeNil)
		So(actual, ShouldResemble, authIPAllowlist)
	})
}

func TestingGetAllAuthIPAllowlists(t *testing.T) {
	t.Parallel()

	Convey("Testing GetAllAuthIPAllowlists", t, func() {
		ctx := memory.Use(context.Background())

		// Out of order alphabetically by ID.
		So(datastore.Put(ctx,
			ts.TestIPAllowlist(ctx, "test-allowlist-3", nil),
			ts.TestIPAllowlist(ctx, "test-allowlist-1", nil),
			ts.TestIPAllowlist(ctx, "test-allowlist-2", nil),
		), ShouldBeNil)

		actualAuthIPAllowlists, err := GetAllAuthIPAllowlists(ctx)
		So(err, ShouldBeNil)

		// Returned in alphabetical order.
		So(actualAuthIPAllowlists, ShouldResemble, []*AuthIPAllowlist{
			ts.TestIPAllowlist(ctx, "test-allowlist-1", nil),
			ts.TestIPAllowlist(ctx, "test-allowlist-2", nil),
			ts.TestIPAllowlist(ctx, "test-allowlist-3", nil),
		})
	})
}

func TestingUpdateAllowlistEntities(t *testing.T) {
	t.Parallel()

	Convey("Testing UpdateAllowlistEntities", t, func() {
		ctx := auth.WithState(memory.Use(context.Background()), &authtest.FakeState{
			Identity:       "user:someone@example.com",
			IdentityGroups: []string{AdminGroup},
		})
		ctx = clock.Set(ctx, testclock.New(ts.TestCreatedTS))
		ctx = info.SetImageVersion(ctx, "test-version")
		ctx, taskScheduler := tq.TestingContext(txndefer.FilterRDS(ctx), nil)

		So(datastore.Put(ctx,
			ts.TestIPAllowlist(ctx, "test-allowlist-1", nil),
			ts.TestIPAllowlist(ctx, "test-allowlist-2", []string{"0.0.0.0/24", "127.0.0.1/20"}),
		), ShouldBeNil)

		baseSubnetMap := map[string][]string{
			"test-allowlist-1": {"127.0.0.1/10", "127.0.0.1/20"},
			"test-allowlist-2": {"0.0.0.0/24", "127.0.0.1/20"},
		}
		baseAllowlistSlice := []*AuthIPAllowlist{
			{
				AuthVersionedEntityMixin: AuthVersionedEntityMixin{
					ModifiedTS:    ts.TestCreatedTS,
					ModifiedBy:    "user:someone@example.com",
					AuthDBRev:     1,
					AuthDBPrevRev: 1337,
				},
				Kind:        "AuthIPWhitelist",
				ID:          "test-allowlist-1",
				Parent:      RootKey(ctx),
				Subnets:     []string{"127.0.0.1/10", "127.0.0.1/20"},
				Description: fmt.Sprintf("This is a test AuthIPAllowlist %q.", "test-allowlist-1"),
				CreatedTS:   ts.TestCreatedTS,
				CreatedBy:   "user:test-creator@example.com",
			},
			{
				AuthVersionedEntityMixin: AuthVersionedEntityMixin{
					ModifiedTS:    ts.TestCreatedTS,
					ModifiedBy:    "user:someone@example.com",
					AuthDBRev:     1,
					AuthDBPrevRev: 1337,
				},
				Kind:        "AuthIPWhitelist",
				ID:          "test-allowlist-2",
				Parent:      RootKey(ctx),
				Subnets:     []string{"0.0.0.0/24", "127.0.0.1/20"},
				Description: fmt.Sprintf("This is a test AuthIPAllowlist %q.", "test-allowlist-2"),
				CreatedTS:   ts.TestCreatedTS,
				CreatedBy:   "user:test-creator@example.com",
			},
		}

		allowlistToCreate := &AuthIPAllowlist{
			AuthVersionedEntityMixin: AuthVersionedEntityMixin{
				ModifiedTS:    ts.TestCreatedTS,
				ModifiedBy:    "user:someone@example.com",
				AuthDBRev:     1,
				AuthDBPrevRev: 0,
			},
			Kind:        "AuthIPWhitelist",
			ID:          "test-allowlist-3",
			Parent:      RootKey(ctx),
			Subnets:     []string{"123.4.5.6"},
			Description: "Imported from ip_allowlist.cfg",
			CreatedTS:   ts.TestCreatedTS,
			CreatedBy:   "user:someone@example.com",
		}

		Convey("Create allowlist entity", func() {
			baseSubnetMap["test-allowlist-3"] = []string{"123.4.5.6"}
			So(UpdateAllowlistEntities(ctx, baseSubnetMap, false), ShouldBeNil)
			allowlists, err := GetAllAuthIPAllowlists(ctx)
			So(err, ShouldBeNil)
			expectedSlice := append(baseAllowlistSlice, allowlistToCreate)
			So(allowlists, ShouldResemble, expectedSlice)
		})

		Convey("Update allowlist entity", func() {
			baseSubnetMap["test-allowlist-1"] = []string{"122.22.44.66"}
			So(UpdateAllowlistEntities(ctx, baseSubnetMap, false), ShouldBeNil)
			allowlists, err := GetAllAuthIPAllowlists(ctx)
			baseAllowlistSlice[0].Subnets = []string{"122.22.44.66"}
			So(err, ShouldBeNil)
			So(allowlists, ShouldResemble, baseAllowlistSlice)
		})

		Convey("Delete allowlist entity", func() {
			delete(baseSubnetMap, "test-allowlist-1")
			So(UpdateAllowlistEntities(ctx, baseSubnetMap, false), ShouldBeNil)
			allowlists, err := GetAllAuthIPAllowlists(ctx)
			expectedSlice := baseAllowlistSlice[1:]
			So(err, ShouldBeNil)
			So(allowlists, ShouldResemble, expectedSlice)
		})

		Convey("Multiple allowlist entity changes", func() {
			baseSubnetMap["test-allowlist-3"] = []string{"123.4.5.6"}
			baseSubnetMap["test-allowlist-1"] = []string{"122.22.44.66"}
			delete(baseSubnetMap, "test-allowlist-2")
			So(UpdateAllowlistEntities(ctx, baseSubnetMap, false), ShouldBeNil)
			allowlists, err := GetAllAuthIPAllowlists(ctx)
			allowlist0Copy := *baseAllowlistSlice[0]
			allowlist0Copy.Subnets = baseSubnetMap["test-allowlist-1"]
			expectedAllowlists := []*AuthIPAllowlist{&allowlist0Copy, allowlistToCreate}
			So(err, ShouldBeNil)
			So(allowlists, ShouldResemble, expectedAllowlists)

			state1, err := GetReplicationState(ctx)
			So(err, ShouldBeNil)
			So(state1.AuthDBRev, ShouldEqual, 1)
			tasks := taskScheduler.Tasks()
			So(tasks, ShouldHaveLength, 2)
			processChangeTask := tasks[0]
			So(processChangeTask.Class, ShouldEqual, "process-change-task")
			So(processChangeTask.Payload, ShouldResembleProto, &taskspb.ProcessChangeTask{AuthDbRev: 1})
			replicationTask := tasks[1]
			So(replicationTask.Class, ShouldEqual, "replication-task")
			So(replicationTask.Payload, ShouldResembleProto, &taskspb.ReplicationTask{AuthDbRev: 1})

			entities, err := ts.GetAllDatastoreEntities(ctx, "AuthIPWhitelistHistory", HistoricalRevisionKey(ctx, 1))
			So(err, ShouldBeNil)
			So(entities, ShouldHaveLength, 3)
			historicalEntity := entities[0]
			So(ts.GetDatastoreKey(historicalEntity).String(), ShouldEqual, "dev~app::/AuthGlobalConfig,\"root\"/Rev,1/AuthIPWhitelistHistory,\"test-allowlist-1\"")
			So(ts.GetStringProp(historicalEntity, "description"), ShouldEqual, baseAllowlistSlice[0].Description)
			So(ts.GetStringSliceProp(historicalEntity, "subnets"), ShouldResemble, allowlist0Copy.Subnets)
			So(ts.GetStringProp(historicalEntity, "modified_by"), ShouldEqual, "user:someone@example.com")
			So(ts.GetTimeProp(historicalEntity, "modified_ts").Unix(), ShouldEqual, ts.TestCreatedTS.Unix())
			So(ts.GetInt64Prop(historicalEntity, "auth_db_rev"), ShouldEqual, 1)
			So(ts.GetInt64Prop(historicalEntity, "auth_db_prev_rev"), ShouldEqual, 1337)
			So(ts.GetStringProp(historicalEntity, "auth_db_change_comment"), ShouldEqual, "Go pRPC API")
			So(ts.GetStringProp(historicalEntity, "auth_db_app_version"), ShouldEqual, "test-version")

			historicalEntity = entities[1]
			So(ts.GetDatastoreKey(historicalEntity).String(), ShouldEqual, "dev~app::/AuthGlobalConfig,\"root\"/Rev,1/AuthIPWhitelistHistory,\"test-allowlist-2\"")
			So(ts.GetStringProp(historicalEntity, "description"), ShouldEqual, baseAllowlistSlice[1].Description)
			So(ts.GetStringSliceProp(historicalEntity, "subnets"), ShouldResemble, baseAllowlistSlice[1].Subnets)
			So(ts.GetStringProp(historicalEntity, "modified_by"), ShouldEqual, "user:someone@example.com")
			So(ts.GetTimeProp(historicalEntity, "modified_ts").Unix(), ShouldEqual, ts.TestCreatedTS.Unix())
			So(ts.GetInt64Prop(historicalEntity, "auth_db_rev"), ShouldEqual, 1)
			So(ts.GetInt64Prop(historicalEntity, "auth_db_prev_rev"), ShouldEqual, 1337)
			So(ts.GetStringProp(historicalEntity, "auth_db_change_comment"), ShouldEqual, "Go pRPC API")
			So(ts.GetStringProp(historicalEntity, "auth_db_app_version"), ShouldEqual, "test-version")
			So(ts.GetBoolProp(historicalEntity, "auth_db_deleted"), ShouldBeTrue)

			historicalEntity = entities[2]
			So(ts.GetDatastoreKey(historicalEntity).String(), ShouldEqual, "dev~app::/AuthGlobalConfig,\"root\"/Rev,1/AuthIPWhitelistHistory,\"test-allowlist-3\"")
			So(ts.GetStringProp(historicalEntity, "description"), ShouldEqual, allowlistToCreate.Description)
			So(ts.GetStringSliceProp(historicalEntity, "subnets"), ShouldResemble, allowlistToCreate.Subnets)
			So(ts.GetStringProp(historicalEntity, "modified_by"), ShouldEqual, "user:someone@example.com")
			So(ts.GetTimeProp(historicalEntity, "modified_ts").Unix(), ShouldEqual, ts.TestCreatedTS.Unix())
			So(ts.GetInt64Prop(historicalEntity, "auth_db_rev"), ShouldEqual, 1)
			So(ts.GetProp(historicalEntity, "auth_db_prev_rev"), ShouldBeNil)
			So(ts.GetStringProp(historicalEntity, "auth_db_change_comment"), ShouldEqual, "Go pRPC API")
			So(ts.GetStringProp(historicalEntity, "auth_db_app_version"), ShouldEqual, "test-version")

			// Check no properties are indexed.
			for k := range historicalEntity {
				So(ts.IsPropIndexed(historicalEntity, k), ShouldBeFalse)
			}
		})
	})
}

func TestingAuthGlobalConfig(t *testing.T) {
	t.Parallel()

	Convey("Testing GetAuthGlobalConfig", t, func() {
		ctx := memory.Use(context.Background())

		_, err := GetAuthGlobalConfig(ctx)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		cfg := ts.TestAuthGlobalConfig(ctx)
		err = datastore.Put(ctx, cfg)
		So(err, ShouldBeNil)

		actual, err := GetAuthGlobalConfig(ctx)
		So(err, ShouldBeNil)
		So(actual, ShouldResemble, cfg)
	})

	Convey("Testing UpdateAuthGlobalConfig", t, func() {
		ctx := auth.WithState(memory.Use(context.Background()), &authtest.FakeState{
			Identity:       "user:someone@example.com",
			IdentityGroups: []string{AdminGroup},
		})
		ctx = clock.Set(ctx, testclock.New(ts.TestCreatedTS))
		ctx = info.SetImageVersion(ctx, "test-version")
		ctx, taskScheduler := tq.TestingContext(txndefer.FilterRDS(ctx), nil)
		oauthcfgpb := &configspb.OAuthConfig{
			PrimaryClientId:     "new-test-client-id",
			PrimaryClientSecret: "new-test-client-secret",
			ClientIds: []string{
				"new-test-client-id-1",
				"new-test-client-id-2",
			},
			TokenServerUrl: "https://new-token-server-url.example.com",
		}
		seccfgpb := TestSecurityConfig()

		Convey("Creating new AuthGlobalConfig", func() {
			So(UpdateAuthGlobalConfig(ctx, oauthcfgpb, seccfgpb, false), ShouldBeNil)
			updatedCfg, err := GetAuthGlobalConfig(ctx)
			So(err, ShouldBeNil)
			So(updatedCfg, ShouldResemble, &AuthGlobalConfig{
				AuthVersionedEntityMixin: AuthVersionedEntityMixin{
					ModifiedTS:    ts.TestCreatedTS,
					ModifiedBy:    "user:someone@example.com",
					AuthDBRev:     1,
					AuthDBPrevRev: 0,
				},
				Kind:                     "AuthGlobalConfig",
				ID:                       "root",
				OAuthClientID:            "new-test-client-id",
				OAuthAdditionalClientIDs: []string{"new-test-client-id-1", "new-test-client-id-2"},
				OAuthClientSecret:        "new-test-client-secret",
				TokenServerURL:           "https://new-token-server-url.example.com",
				SecurityConfig:           TestSecurityConfigBlob(),
			})
			state1, err := GetReplicationState(ctx)
			So(err, ShouldBeNil)
			So(state1.AuthDBRev, ShouldEqual, 1)
			tasks := taskScheduler.Tasks()
			So(tasks, ShouldHaveLength, 2)
			processChangeTask := tasks[0]
			So(processChangeTask.Class, ShouldEqual, "process-change-task")
			So(processChangeTask.Payload, ShouldResembleProto, &taskspb.ProcessChangeTask{AuthDbRev: 1})
			replicationTask := tasks[1]
			So(replicationTask.Class, ShouldEqual, "replication-task")
			So(replicationTask.Payload, ShouldResembleProto, &taskspb.ReplicationTask{AuthDbRev: 1})

			entities, err := ts.GetAllDatastoreEntities(ctx, "AuthGlobalConfigHistory", HistoricalRevisionKey(ctx, 1))
			So(err, ShouldBeNil)
			So(entities, ShouldHaveLength, 1)
			historicalEntity := entities[0]
			So(ts.GetDatastoreKey(historicalEntity).String(), ShouldEqual, "dev~app::/AuthGlobalConfig,\"root\"/Rev,1/AuthGlobalConfigHistory,\"root\"")
			So(ts.GetStringProp(historicalEntity, "oauth_client_id"), ShouldEqual, "new-test-client-id")
			So(ts.GetStringProp(historicalEntity, "oauth_client_secret"), ShouldEqual, "new-test-client-secret")
			So(ts.GetStringProp(historicalEntity, "token_server_url"), ShouldEqual, "https://new-token-server-url.example.com")
			So(ts.GetStringSliceProp(historicalEntity, "oauth_additional_client_ids"), ShouldResemble, []string{"new-test-client-id-1", "new-test-client-id-2"})
			So(ts.GetStringProp(historicalEntity, "modified_by"), ShouldEqual, "user:someone@example.com")
			So(ts.GetTimeProp(historicalEntity, "modified_ts").Unix(), ShouldEqual, ts.TestCreatedTS.Unix())
			So(ts.GetInt64Prop(historicalEntity, "auth_db_rev"), ShouldEqual, 1)
			So(ts.GetProp(historicalEntity, "auth_db_prev_rev"), ShouldBeNil)
			So(ts.GetStringProp(historicalEntity, "auth_db_change_comment"), ShouldEqual, "Go pRPC API")
			So(ts.GetStringProp(historicalEntity, "auth_db_app_version"), ShouldEqual, "test-version")
			So(ts.GetBoolProp(historicalEntity, "auth_db_deleted"), ShouldBeFalse)
		})

		Convey("Updating AuthGlobalConfig", func() {
			So(datastore.Put(ctx, ts.TestAuthGlobalConfig(ctx)), ShouldBeNil)
			So(UpdateAuthGlobalConfig(ctx, oauthcfgpb, seccfgpb, false), ShouldBeNil)
			updatedCfg, err := GetAuthGlobalConfig(ctx)
			So(err, ShouldBeNil)
			So(updatedCfg, ShouldResemble, &AuthGlobalConfig{
				AuthVersionedEntityMixin: AuthVersionedEntityMixin{
					ModifiedTS:    ts.TestCreatedTS,
					ModifiedBy:    "user:someone@example.com",
					AuthDBRev:     1,
					AuthDBPrevRev: 1337,
				},
				Kind:                     "AuthGlobalConfig",
				ID:                       "root",
				OAuthClientID:            "new-test-client-id",
				OAuthAdditionalClientIDs: []string{"new-test-client-id-1", "new-test-client-id-2"},
				OAuthClientSecret:        "new-test-client-secret",
				TokenServerURL:           "https://new-token-server-url.example.com",
				SecurityConfig:           TestSecurityConfigBlob(),
			})
			state1, err := GetReplicationState(ctx)
			So(err, ShouldBeNil)
			So(state1.AuthDBRev, ShouldEqual, 1)
			tasks := taskScheduler.Tasks()
			So(tasks, ShouldHaveLength, 2)
			processChangeTask := tasks[0]
			So(processChangeTask.Class, ShouldEqual, "process-change-task")
			So(processChangeTask.Payload, ShouldResembleProto, &taskspb.ProcessChangeTask{AuthDbRev: 1})
			replicationTask := tasks[1]
			So(replicationTask.Class, ShouldEqual, "replication-task")
			So(replicationTask.Payload, ShouldResembleProto, &taskspb.ReplicationTask{AuthDbRev: 1})

			entities, err := ts.GetAllDatastoreEntities(ctx, "AuthGlobalConfigHistory", HistoricalRevisionKey(ctx, 1))
			So(err, ShouldBeNil)
			So(entities, ShouldHaveLength, 1)
			historicalEntity := entities[0]
			So(ts.GetDatastoreKey(historicalEntity).String(), ShouldEqual, "dev~app::/AuthGlobalConfig,\"root\"/Rev,1/AuthGlobalConfigHistory,\"root\"")
			So(ts.GetStringProp(historicalEntity, "oauth_client_id"), ShouldEqual, "new-test-client-id")
			So(ts.GetStringProp(historicalEntity, "oauth_client_secret"), ShouldEqual, "new-test-client-secret")
			So(ts.GetStringProp(historicalEntity, "token_server_url"), ShouldEqual, "https://new-token-server-url.example.com")
			So(GetByteSliceProp(historicalEntity, "security_config"), ShouldResemble, TestSecurityConfigBlob())
			So(ts.GetStringSliceProp(historicalEntity, "oauth_additional_client_ids"), ShouldResemble, []string{"new-test-client-id-1", "new-test-client-id-2"})
			So(ts.GetStringProp(historicalEntity, "modified_by"), ShouldEqual, "user:someone@example.com")
			So(ts.GetTimeProp(historicalEntity, "modified_ts").Unix(), ShouldEqual, ts.TestCreatedTS.Unix())
			So(ts.GetInt64Prop(historicalEntity, "auth_db_rev"), ShouldEqual, 1)
			So(ts.GetInt64Prop(historicalEntity, "auth_db_prev_rev"), ShouldEqual, 1337)
			So(ts.GetStringProp(historicalEntity, "auth_db_change_comment"), ShouldEqual, "Go pRPC API")
			So(ts.GetStringProp(historicalEntity, "auth_db_app_version"), ShouldEqual, "test-version")
			So(ts.GetBoolProp(historicalEntity, "auth_db_deleted"), ShouldBeFalse)
		})
	})
}

func TestingAuthRealmsConfig(t *testing.T) {
	t.Parallel()

	getCtx := func() (context.Context, *tqtesting.Scheduler) {
		ctx := auth.WithState(memory.Use(context.Background()), &authtest.FakeState{
			Identity: "user:someone@example.com",
		})
		ctx = clock.Set(ctx, testclock.New(ts.TestCreatedTS))
		ctx = info.SetImageVersion(ctx, "test-version")
		return tq.TestingContext(txndefer.FilterRDS(ctx), nil)
	}

	Convey("Testing GetAuthRealmsGlobals", t, func() {
		ctx := memory.Use(context.Background())

		_, err := GetAuthRealmsGlobals(ctx)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		realmGlobals := TestAuthRealmsGlobals(ctx)
		err = datastore.Put(ctx, realmGlobals)
		So(err, ShouldBeNil)

		actual, err := GetAuthRealmsGlobals(ctx)
		So(err, ShouldBeNil)
		So(actual, ShouldResemble, realmGlobals)
	})

	Convey("Testing GetAuthProjectRealms", t, func() {
		ctx := memory.Use(context.Background())

		testProject := "testproject"
		_, err := GetAuthProjectRealms(ctx, testProject)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		projectRealms := TestAuthProjectRealms(ctx, testProject)
		err = datastore.Put(ctx, projectRealms)
		So(err, ShouldBeNil)

		actual, err := GetAuthProjectRealms(ctx, testProject)
		So(err, ShouldBeNil)
		So(actual, ShouldResemble, projectRealms)
	})

	Convey("Testing GetAuthProjectRealmsMeta", t, func() {
		ctx := memory.Use(context.Background())

		testProject := "testproject"
		_, err := GetAuthProjectRealmsMeta(ctx, testProject)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		projectRealms := TestAuthProjectRealms(ctx, testProject)
		projectRealmsMeta := makeAuthProjectRealmsMeta(ctx, testProject)

		So(datastore.Put(ctx, projectRealms), ShouldBeNil)
		So(datastore.Put(ctx, projectRealmsMeta), ShouldBeNil)

		actual, err := GetAuthProjectRealmsMeta(ctx, testProject)
		So(err, ShouldBeNil)
		So(actual, ShouldResemble, projectRealmsMeta)
		actualID, err := actual.projectID()
		So(err, ShouldBeNil)
		So(actualID, ShouldEqual, testProject)
	})

	Convey("Testing GetAllAuthProjectRealmsMeta", t, func() {
		ctx := memory.Use(context.Background())

		testProjects := []string{"testproject-1", "testproject-2", "testproject-3"}
		projectRealms := make([]*AuthProjectRealms, len(testProjects))
		projectRealmsMeta := make([]*AuthProjectRealmsMeta, len(testProjects))
		for i, project := range testProjects {
			projectRealms[i] = TestAuthProjectRealms(ctx, project)
			projectRealmsMeta[i] = makeAuthProjectRealmsMeta(ctx, project)
		}

		So(datastore.Put(ctx, projectRealms, projectRealmsMeta), ShouldBeNil)

		actual, err := GetAllAuthProjectRealmsMeta(ctx)
		So(err, ShouldBeNil)
		So(actual, ShouldResemble, projectRealmsMeta)
		for idx, proj := range testProjects {
			id, err := actual[idx].projectID()
			So(err, ShouldBeNil)
			So(id, ShouldEqual, proj)
		}
	})

	Convey("Testing UpdateAuthRealmsGlobals", t, func() {
		Convey("no previous AuthRealmsGlobals entity present", func() {
			ctx, ts := getCtx()

			permCfg := &configspb.PermissionsConfig{
				Role: []*configspb.PermissionsConfig_Role{
					{
						Name: "role/test.role",
						Permissions: []string{
							"test.perm.create",
						},
					},
				},
			}
			protoPerm := &protocol.Permission{
				Name:     "test.perm.create",
				Internal: false,
			}

			err := UpdateAuthRealmsGlobals(ctx, permCfg, false)
			So(err, ShouldBeNil)
			So(ts.Tasks(), ShouldHaveLength, 2)

			fetched, err := GetAuthRealmsGlobals(ctx)
			So(err, ShouldBeNil)
			So(fetched.PermissionsList.GetPermissions()[0], ShouldResembleProto, protoPerm)
		})

		Convey("updating permissions entity already present", func() {
			ctx, ts := getCtx()

			permCreate, _ := proto.Marshal(&protocol.Permission{
				Name: "test.perm.create",
			})
			permTwoCreate, _ := proto.Marshal(&protocol.Permission{
				Name: "testtwo.perm.delete",
			})
			permIntSched, _ := proto.Marshal(&protocol.Permission{
				Name:     "testint.perm.schedule",
				Internal: true,
			})

			authRealmGlobals := TestAuthRealmsGlobals(ctx)
			// this is a little incosistent with how exactly it'll be in datastore but
			// sinc we can't get the exact format that the python version got, this is
			// the closest we can get which is what it looks like after it's been unmarshalled
			// from python.
			authRealmGlobals.Permissions = []string{
				string(permCreate),
				string(permTwoCreate),
				string(permIntSched),
			}

			datastore.Put(ctx, authRealmGlobals)

			permsCfg := &configspb.PermissionsConfig{
				Role: []*configspb.PermissionsConfig_Role{
					{
						Name: "role/test.role",
						Permissions: []string{
							"test.perm.create",
						},
						Includes: []string{},
					},
					{
						Name: "role/test.role.two",
						Permissions: []string{
							"testtwo.perm.delete",
						},
					},
					{
						Name: "role/luci.internal.testint.role",
						Permissions: []string{
							"testint.perm.schedule",
						},
					},
				},
			}

			So(UpdateAuthRealmsGlobals(ctx, permsCfg, false), ShouldBeNil)
			So(ts.Tasks(), ShouldHaveLength, 2)
		})
	})
}

func TestingGetAuthDBSnapshot(t *testing.T) {
	t.Parallel()
	ctx := memory.Use(context.Background())

	Convey("Testing GetAuthDBSnapshot", t, func() {
		_, err := GetAuthDBSnapshot(ctx, 42, false)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		snapshot := ts.TestAuthDBSnapshot(ctx, 42)

		err = datastore.Put(ctx, snapshot)
		So(err, ShouldBeNil)

		actual, err := GetAuthDBSnapshot(ctx, 42, false)
		So(err, ShouldBeNil)
		So(actual, ShouldResemble, snapshot)

		err = datastore.Put(ctx, snapshot)
		So(err, ShouldBeNil)

		actual, err = GetAuthDBSnapshot(ctx, 42, false)
		So(err, ShouldBeNil)
		So(actual, ShouldResemble, snapshot)
	})

	Convey("Testing GetAuthDBSnapshotLatest", t, func() {
		_, err := GetAuthDBSnapshotLatest(ctx)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		snapshot := ts.TestAuthDBSnapshot(ctx, 42)

		authDBSnapshotLatest := &AuthDBSnapshotLatest{
			Kind:         "AuthDBSnapshotLatest",
			ID:           "latest",
			AuthDBRev:    snapshot.ID,
			AuthDBSha256: snapshot.AuthDBSha256,
			ModifiedTS:   TestModifiedTS,
		}
		err = datastore.Put(ctx, authDBSnapshotLatest)

		So(err, ShouldBeNil)

		actual, err := GetAuthDBSnapshotLatest(ctx)
		So(err, ShouldBeNil)
		So(actual, ShouldResemble, authDBSnapshotLatest)
	})

	Convey("Testing unshardAuthDB", t, func() {
		authDBShard1 := &AuthDBShard{
			Kind: "AuthDBShard",
			ID:   "42:7F404D83A3F440591C25A09B0A471EC4BB7D4EA3B50C081BCE37AA879E15EB69",
			Blob: []byte("half-1"),
		}
		authDBShard2 := &AuthDBShard{
			Kind: "AuthDBShard",
			ID:   "42:55915DB56DAD50F22BD882DACEE545FEFCA583CB8B3DACC4E5D9CAC9A4A2460C",
			Blob: []byte("half-2"),
		}
		shardIDs := []string{authDBShard1.ID, authDBShard2.ID}

		expectedBlob := []byte("half-1half-2")
		So(datastore.Put(ctx, authDBShard1), ShouldBeNil)
		So(datastore.Put(ctx, authDBShard2), ShouldBeNil)

		actualBlob, err := unshardAuthDB(ctx, shardIDs)
		So(err, ShouldBeNil)
		So(actualBlob, ShouldResemble, expectedBlob)
	})

	Convey("Testing GetAuthDBSnapshot with sharded DB", t, func() {
		snapshot, expectedAuthDB, err := ts.TestAuthDBSnapshotSharded(ctx, 42, 3)
		So(err, ShouldBeNil)
		So(datastore.Put(ctx, snapshot), ShouldBeNil)

		actualSnapshot, err := GetAuthDBSnapshot(ctx, 42, false)
		So(err, ShouldBeNil)
		So(actualSnapshot.AuthDBDeflated, ShouldResemble, expectedAuthDB)

		actualSnapshot, err = GetAuthDBSnapshot(ctx, 42, true)
		So(err, ShouldBeNil)
		So(actualSnapshot.AuthDBDeflated, ShouldBeNil)
	})
}

func TestingProtoConversion(t *testing.T) {
	t.Parallel()

	Convey("AuthGroup FromProto and ToProto round trip equivalence", t, func() {
		ctx := memory.Use(context.Background())

		empty := &AuthGroup{
			Kind:   "AuthGroup",
			Parent: RootKey(ctx),
		}

		So(AuthGroupFromProto(ctx, empty.ToProto(true)), ShouldResemble, empty)

		g := ts.TestAuthGroup(ctx, "foo-group")
		// Ignore the versioned entity mixin since this doesn't survive the proto conversion round trip.
		g.AuthVersionedEntityMixin = AuthVersionedEntityMixin{}

		So(AuthGroupFromProto(ctx, g.ToProto(true)), ShouldResemble, g)
	})
}
