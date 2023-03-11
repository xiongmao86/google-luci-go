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
	"testing"

	"go.chromium.org/luci/auth_service/api/taskspb"
	"go.chromium.org/luci/auth_service/impl/info"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/gae/filter/txndefer"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"
	"go.chromium.org/luci/server/tq"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/auth_service/testsupport"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestingGetAuthGroup(t *testing.T) {
	t.Parallel()

	Convey("Testing GetAuthGroup", t, func() {
		ctx := memory.Use(context.Background())

		authGroup := TestAuthGroup(ctx, "test-auth-group-1")

		_, err := GetAuthGroup(ctx, "test-auth-group-1")
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		So(datastore.Put(ctx, authGroup), ShouldBeNil)

		actual, err := GetAuthGroup(ctx, "test-auth-group-1")
		So(err, ShouldBeNil)
		So(actual, ShouldResemble, authGroup)
	})
}

func TestingGetAllAuthGroups(t *testing.T) {
	t.Parallel()

	Convey("Testing GetAllAuthGroups", t, func() {
		ctx := memory.Use(context.Background())

		// Out of order alphabetically by ID.
		So(datastore.Put(ctx,
			TestAuthGroup(ctx, "test-auth-group-3"),
			TestAuthGroup(ctx, "test-auth-group-1"),
			TestAuthGroup(ctx, "test-auth-group-2"),
		), ShouldBeNil)

		actualAuthGroups, err := GetAllAuthGroups(ctx)
		So(err, ShouldBeNil)

		// Returned in alphabetical order.
		So(actualAuthGroups, ShouldResemble, []*AuthGroup{
			TestAuthGroup(ctx, "test-auth-group-1"),
			TestAuthGroup(ctx, "test-auth-group-2"),
			TestAuthGroup(ctx, "test-auth-group-3"),
		})
	})
}

func TestingCreateAuthGroup(t *testing.T) {
	t.Parallel()

	Convey("CreateAuthGroup", t, func() {
		ctx := auth.WithState(memory.Use(context.Background()), &authtest.FakeState{
			Identity: "user:someone@example.com",
		})
		ctx = clock.Set(ctx, testclock.New(TestCreatedTS))
		ctx = info.SetImageVersion(ctx, "test-version")
		ctx, taskScheduler := tq.TestingContext(txndefer.FilterRDS(ctx), nil)

		Convey("empty group name", func() {
			group := TestAuthGroup(ctx, "")

			_, err := CreateAuthGroup(ctx, group)
			So(err, ShouldEqual, ErrInvalidName)
		})

		Convey("invalid group name", func() {
			group := TestAuthGroup(ctx, "foo^")

			_, err := CreateAuthGroup(ctx, group)
			So(err, ShouldEqual, ErrInvalidName)
		})

		Convey("external group name", func() {
			group := TestAuthGroup(ctx, "mdb/foo")

			_, err := CreateAuthGroup(ctx, group)
			So(err, ShouldEqual, ErrInvalidName)
		})

		Convey("group name that already exists", func() {
			So(datastore.Put(ctx,
				TestAuthGroup(ctx, "foo"),
			), ShouldBeNil)

			group := TestAuthGroup(ctx, "foo")

			_, err := CreateAuthGroup(ctx, group)
			So(err, ShouldEqual, ErrAlreadyExists)
		})

		Convey("invalid member identities", func() {
			group := TestAuthGroup(ctx, "foo")
			group.Members = []string{"no-prefix@google.com"}

			_, err := CreateAuthGroup(ctx, group)
			So(err, ShouldUnwrapTo, ErrInvalidIdentity)
			So(err, ShouldErrLike, "bad identity string \"no-prefix@google.com\"")
		})

		Convey("project member identities", func() {
			group := TestAuthGroup(ctx, "foo")
			group.Members = []string{"project:abc"}

			_, err := CreateAuthGroup(ctx, group)
			So(err, ShouldUnwrapTo, ErrInvalidIdentity)
			So(err, ShouldErrLike, `"project:..." identities aren't allowed in groups`)
		})

		Convey("invalid identity globs", func() {
			group := TestAuthGroup(ctx, "foo")
			group.Globs = []string{"*@no-prefix.com"}

			_, err := CreateAuthGroup(ctx, group)
			So(err, ShouldUnwrapTo, ErrInvalidIdentity)
			So(err, ShouldErrLike, "bad identity glob string \"*@no-prefix.com\"")
		})

		Convey("project identity globs", func() {
			group := TestAuthGroup(ctx, "foo")
			group.Globs = []string{"project:*"}

			_, err := CreateAuthGroup(ctx, group)
			So(err, ShouldUnwrapTo, ErrInvalidIdentity)
			So(err, ShouldErrLike, `"project:..." globs aren't allowed in groups`)
		})

		Convey("all referenced groups must exist", func() {
			group := TestAuthGroup(ctx, "foo")
			group.Owners = "bar"
			group.Nested = []string{"baz", "qux"}

			_, err := CreateAuthGroup(ctx, group)
			So(err, ShouldUnwrapTo, ErrInvalidReference)
			So(err, ShouldErrLike, "some referenced groups don't exist: baz, qux, bar")
		})

		Convey("owner must exist", func() {
			group := TestAuthGroup(ctx, "foo")
			group.Owners = "bar"

			_, err := CreateAuthGroup(ctx, group)
			So(err, ShouldErrLike, "bar")
		})

		Convey("with empty owners uses 'administrators' group", func() {
			So(datastore.Put(ctx,
				TestAuthGroup(ctx, AdminGroup),
			), ShouldBeNil)

			group := EmptyAuthGroup(ctx, "foo")
			group.Owners = ""

			createdGroup, err := CreateAuthGroup(ctx, group)
			So(err, ShouldBeNil)
			So(createdGroup.Owners, ShouldEqual, AdminGroup)
		})

		Convey("group can own itself", func() {
			group := EmptyAuthGroup(ctx, "foo")
			group.Owners = "foo"

			createdGroup, err := CreateAuthGroup(ctx, group)
			So(err, ShouldBeNil)
			So(createdGroup.Owners, ShouldEqual, createdGroup.ID)
		})

		Convey("successfully writes to datastore", func() {
			group := EmptyAuthGroup(ctx, "foo")

			createdGroup, err := CreateAuthGroup(ctx, group)
			So(err, ShouldBeNil)
			So(createdGroup.ID, ShouldEqual, group.ID)
			So(createdGroup.Description, ShouldEqual, group.Description)
			So(createdGroup.Owners, ShouldEqual, group.Owners)
			So(createdGroup.Members, ShouldResemble, group.Members)
			So(createdGroup.Globs, ShouldResemble, group.Globs)
			So(createdGroup.Nested, ShouldResemble, group.Nested)
			So(createdGroup.CreatedBy, ShouldEqual, "user:someone@example.com")
			So(createdGroup.CreatedTS.Unix(), ShouldEqual, TestCreatedTS.Unix())
			So(createdGroup.ModifiedBy, ShouldEqual, "user:someone@example.com")
			So(createdGroup.ModifiedTS.Unix(), ShouldEqual, TestCreatedTS.Unix())
			So(createdGroup.AuthDBRev, ShouldEqual, 1)
			So(createdGroup.AuthDBPrevRev, ShouldEqual, 0)

			fetchedGroup, err := GetAuthGroup(ctx, "foo")
			So(err, ShouldBeNil)
			So(fetchedGroup.ID, ShouldEqual, group.ID)
			So(fetchedGroup.Description, ShouldEqual, group.Description)
			So(fetchedGroup.Owners, ShouldEqual, group.Owners)
			So(fetchedGroup.Members, ShouldResemble, group.Members)
			So(fetchedGroup.Globs, ShouldResemble, group.Globs)
			So(fetchedGroup.Nested, ShouldResemble, group.Nested)
			So(fetchedGroup.CreatedBy, ShouldEqual, "user:someone@example.com")
			So(fetchedGroup.CreatedTS.Unix(), ShouldEqual, TestCreatedTS.Unix())
			So(fetchedGroup.ModifiedBy, ShouldEqual, "user:someone@example.com")
			So(fetchedGroup.ModifiedTS.Unix(), ShouldEqual, TestCreatedTS.Unix())
			So(fetchedGroup.AuthDBRev, ShouldEqual, 1)
			So(fetchedGroup.AuthDBPrevRev, ShouldEqual, 0)
		})

		Convey("updates AuthDB revision only on successful write", func() {
			// Create a group.
			{
				group1 := EmptyAuthGroup(ctx, "foo")

				createdGroup1, err := CreateAuthGroup(ctx, group1)
				So(err, ShouldBeNil)
				So(createdGroup1.AuthDBRev, ShouldEqual, 1)
				So(createdGroup1.AuthDBPrevRev, ShouldEqual, 0)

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
			}

			// Create a second group.
			{
				group2 := EmptyAuthGroup(ctx, "foo2")

				createdGroup2, err := CreateAuthGroup(ctx, group2)
				So(err, ShouldBeNil)
				So(createdGroup2.AuthDBRev, ShouldEqual, 2)
				So(createdGroup2.AuthDBPrevRev, ShouldEqual, 0)

				state2, err := GetReplicationState(ctx)
				So(err, ShouldBeNil)
				So(state2.AuthDBRev, ShouldEqual, 2)
				tasks := taskScheduler.Tasks()
				So(tasks, ShouldHaveLength, 4)
			}

			// Try to create another group the same as the second, which should fail.
			{
				_, err := CreateAuthGroup(ctx, EmptyAuthGroup(ctx, "foo2"))
				So(err, ShouldBeError)

				state3, err := GetReplicationState(ctx)
				So(err, ShouldBeNil)
				So(state3.AuthDBRev, ShouldEqual, 2)
				tasks := taskScheduler.Tasks()
				So(tasks, ShouldHaveLength, 4)
			}
		})

		Convey("creates historical group entities", func() {
			// Create a group.
			{
				group := EmptyAuthGroup(ctx, "foo")

				_, err := CreateAuthGroup(ctx, group)
				So(err, ShouldBeNil)

				entities, err := GetAllDatastoreEntities(ctx, "AuthGroupHistory", HistoricalRevisionKey(ctx, 1))
				So(err, ShouldBeNil)
				So(entities, ShouldHaveLength, 1)
				historicalEntity := entities[0]
				So(GetDatastoreKey(historicalEntity).String(), ShouldEqual, "dev~app::/AuthGlobalConfig,\"root\"/Rev,1/AuthGroupHistory,\"foo\"")
				So(GetStringProp(historicalEntity, "description"), ShouldEqual, group.Description)
				So(GetStringProp(historicalEntity, "owners"), ShouldEqual, group.Owners)
				So(GetStringSliceProp(historicalEntity, "members"), ShouldResemble, group.Members)
				So(GetStringSliceProp(historicalEntity, "globs"), ShouldResemble, group.Globs)
				So(GetStringSliceProp(historicalEntity, "nested"), ShouldResemble, group.Nested)
				So(GetStringProp(historicalEntity, "created_by"), ShouldEqual, "user:someone@example.com")
				So(GetTimeProp(historicalEntity, "created_ts").Unix(), ShouldEqual, TestCreatedTS.Unix())
				So(GetStringProp(historicalEntity, "modified_by"), ShouldEqual, "user:someone@example.com")
				So(GetTimeProp(historicalEntity, "modified_ts").Unix(), ShouldEqual, TestCreatedTS.Unix())
				So(GetInt64Prop(historicalEntity, "auth_db_rev"), ShouldEqual, 1)
				So(GetProp(historicalEntity, "auth_db_prev_rev"), ShouldBeNil)
				So(GetBoolProp(historicalEntity, "auth_db_deleted"), ShouldBeFalse)
				So(GetStringProp(historicalEntity, "auth_db_change_comment"), ShouldEqual, "Go pRPC API")
				So(GetStringProp(historicalEntity, "auth_db_app_version"), ShouldEqual, "test-version")

				// Check no properties are indexed.
				for k := range historicalEntity {
					So(IsPropIndexed(historicalEntity, k), ShouldBeFalse)
				}
			}

			// Create a second group.
			{
				group := EmptyAuthGroup(ctx, "foo2")

				_, err := CreateAuthGroup(ctx, group)
				So(err, ShouldBeNil)

				entities, err := GetAllDatastoreEntities(ctx, "AuthGroupHistory", HistoricalRevisionKey(ctx, 2))
				So(err, ShouldBeNil)
				So(entities, ShouldHaveLength, 1)
				historicalEntity := entities[0]
				So(GetDatastoreKey(historicalEntity).String(), ShouldEqual, "dev~app::/AuthGlobalConfig,\"root\"/Rev,2/AuthGroupHistory,\"foo2\"")
				So(GetStringProp(historicalEntity, "description"), ShouldEqual, group.Description)
				So(GetStringProp(historicalEntity, "owners"), ShouldEqual, group.Owners)
				So(GetStringSliceProp(historicalEntity, "members"), ShouldResemble, group.Members)
				So(GetStringSliceProp(historicalEntity, "globs"), ShouldResemble, group.Globs)
				So(GetStringSliceProp(historicalEntity, "nested"), ShouldResemble, group.Nested)
				So(GetStringProp(historicalEntity, "created_by"), ShouldEqual, "user:someone@example.com")
				So(GetTimeProp(historicalEntity, "created_ts").Unix(), ShouldEqual, TestCreatedTS.Unix())
				So(GetStringProp(historicalEntity, "modified_by"), ShouldEqual, "user:someone@example.com")
				So(GetTimeProp(historicalEntity, "modified_ts").Unix(), ShouldEqual, TestCreatedTS.Unix())
				So(GetInt64Prop(historicalEntity, "auth_db_rev"), ShouldEqual, 2)
				So(GetProp(historicalEntity, "auth_db_prev_rev"), ShouldBeNil)
				So(GetBoolProp(historicalEntity, "auth_db_deleted"), ShouldBeFalse)
				So(GetStringProp(historicalEntity, "auth_db_change_comment"), ShouldEqual, "Go pRPC API")
				So(GetStringProp(historicalEntity, "auth_db_app_version"), ShouldEqual, "test-version")

				// Check no properties are indexed.
				for k := range historicalEntity {
					So(IsPropIndexed(historicalEntity, k), ShouldBeFalse)
				}
			}
		})
	})
}

func TestingUpdateAuthGroup(t *testing.T) {
	t.Parallel()

	Convey("UpdateAuthGroup", t, func() {
		ctx := auth.WithState(memory.Use(context.Background()), &authtest.FakeState{
			Identity:       "user:someone@example.com",
			IdentityGroups: []string{"owners-foo"},
		})
		ctx = clock.Set(ctx, testclock.New(TestCreatedTS))
		ctx = info.SetImageVersion(ctx, "test-version")
		ctx, taskScheduler := tq.TestingContext(txndefer.FilterRDS(ctx), nil)

		// A test group to be put in Datastore for updating.
		group := EmptyAuthGroup(ctx, "foo")
		group.Owners = "owners-foo"

		// Etag to use for the group, derived from the last-modified time.
		etag := `W/"MjAyMS0wOC0xNlQxMjoyMDowMFo="`

		// Set current auth DB revision to 10.
		So(datastore.Put(ctx, TestAuthReplicationState(ctx, 10)), ShouldBeNil)

		Convey("can't update external group", func() {
			group.ID = "mdb/foo"
			So(datastore.Put(ctx, group), ShouldBeNil)
			_, err := UpdateAuthGroup(ctx, group, nil, etag)
			So(err, ShouldErrLike, "cannot update external group")
		})

		Convey("can't update if not an owner", func() {
			ctx := auth.WithState(ctx, &authtest.FakeState{
				Identity: "user:someone@example.com",
			})
			So(datastore.Put(ctx, group), ShouldBeNil)
			_, err := UpdateAuthGroup(ctx, group, nil, etag)
			So(err, ShouldEqual, ErrPermissionDenied)
		})

		Convey("can update if admin", func() {
			ctx := auth.WithState(ctx, &authtest.FakeState{
				Identity:       "user:someone@example.com",
				IdentityGroups: []string{AdminGroup},
			})
			So(datastore.Put(ctx, group), ShouldBeNil)
			_, err := UpdateAuthGroup(ctx, group, nil, etag)
			So(err, ShouldBeNil)
		})

		Convey("can't delete if etag doesn't match", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)
			_, err := UpdateAuthGroup(ctx, group, nil, "bad-etag")
			So(err, ShouldErrLike, ErrConcurrentModification)
		})

		Convey("group name that doesn't exist", func() {
			group.ID = "non-existent-group"
			_, err := UpdateAuthGroup(ctx, group, nil, etag)
			So(err, ShouldEqual, datastore.ErrNoSuchEntity)
		})

		Convey("invalid member identities", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)

			group.Members = []string{"no-prefix@google.com"}

			_, err := UpdateAuthGroup(ctx, group, &fieldmaskpb.FieldMask{Paths: []string{"members"}}, etag)
			So(err, ShouldUnwrapTo, ErrInvalidIdentity)
			So(err, ShouldErrLike, "bad identity string \"no-prefix@google.com\"")
		})

		Convey("project member identities", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)

			group.Members = []string{"project:abc"}

			_, err := UpdateAuthGroup(ctx, group, &fieldmaskpb.FieldMask{Paths: []string{"members"}}, etag)
			So(err, ShouldUnwrapTo, ErrInvalidIdentity)
			So(err, ShouldErrLike, `"project:..." identities aren't allowed in groups`)
		})

		Convey("invalid identity globs", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)

			group.Globs = []string{"*@no-prefix.com"}

			_, err := UpdateAuthGroup(ctx, group, &fieldmaskpb.FieldMask{Paths: []string{"globs"}}, etag)
			So(err, ShouldUnwrapTo, ErrInvalidIdentity)
			So(err, ShouldErrLike, "bad identity glob string \"*@no-prefix.com\"")
		})

		Convey("project identity globs", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)

			group.Globs = []string{"project:*"}

			_, err := UpdateAuthGroup(ctx, group, &fieldmaskpb.FieldMask{Paths: []string{"globs"}}, etag)
			So(err, ShouldUnwrapTo, ErrInvalidIdentity)
			So(err, ShouldErrLike, `"project:..." globs aren't allowed in groups`)
		})

		Convey("all nested groups must exist", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)

			group.Nested = []string{"baz", "qux"}

			_, err := UpdateAuthGroup(ctx, group, &fieldmaskpb.FieldMask{Paths: []string{"nested"}}, etag)
			So(err, ShouldUnwrapTo, ErrInvalidReference)
			So(err, ShouldErrLike, "some referenced groups don't exist")
		})

		Convey("owner must exist", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)

			group.Owners = "bar"

			_, err := UpdateAuthGroup(ctx, group, &fieldmaskpb.FieldMask{Paths: []string{"owners"}}, etag)
			So(err, ShouldErrLike, "bar")
		})

		Convey("with empty owners uses 'administrators' group", func() {
			So(datastore.Put(ctx, TestAuthGroup(ctx, AdminGroup)), ShouldBeNil)
			So(datastore.Put(ctx, group), ShouldBeNil)

			group.Owners = ""

			updatedGroup, err := UpdateAuthGroup(ctx, group, &fieldmaskpb.FieldMask{Paths: []string{"owners"}}, etag)
			So(err, ShouldBeNil)
			So(updatedGroup.Owners, ShouldEqual, AdminGroup)
		})

		Convey("successfully writes to datastore", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)
			So(datastore.Put(ctx, EmptyAuthGroup(ctx, "new-owner-group")), ShouldBeNil)
			So(datastore.Put(ctx, EmptyAuthGroup(ctx, "new-nested-group")), ShouldBeNil)

			group.Description = "updated description"
			group.Owners = "new-owner-group"
			group.Members = []string{"user:updated@example.com"}
			group.Globs = []string{"user:*@updated.com"}
			group.Nested = []string{"new-nested-group"}

			updatedGroup, err := UpdateAuthGroup(ctx, group, nil, etag)
			So(err, ShouldBeNil)
			So(updatedGroup.ID, ShouldEqual, group.ID)
			So(updatedGroup.Description, ShouldEqual, group.Description)
			So(updatedGroup.Owners, ShouldEqual, group.Owners)
			So(updatedGroup.Members, ShouldResemble, group.Members)
			So(updatedGroup.Globs, ShouldResemble, group.Globs)
			So(updatedGroup.Nested, ShouldResemble, group.Nested)
			So(updatedGroup.CreatedBy, ShouldEqual, "user:test-creator@example.com")
			So(updatedGroup.CreatedTS.Unix(), ShouldEqual, TestCreatedTS.Unix())
			So(updatedGroup.ModifiedBy, ShouldEqual, "user:someone@example.com")
			So(updatedGroup.ModifiedTS.Unix(), ShouldEqual, TestCreatedTS.Unix())
			So(updatedGroup.AuthDBRev, ShouldEqual, 11)
			So(updatedGroup.AuthDBPrevRev, ShouldEqual, 1)

			fetchedGroup, err := GetAuthGroup(ctx, "foo")
			So(err, ShouldBeNil)
			So(fetchedGroup.ID, ShouldEqual, group.ID)
			So(fetchedGroup.Description, ShouldEqual, group.Description)
			So(fetchedGroup.Owners, ShouldEqual, group.Owners)
			So(fetchedGroup.Members, ShouldResemble, group.Members)
			So(fetchedGroup.Globs, ShouldResemble, group.Globs)
			So(fetchedGroup.Nested, ShouldResemble, group.Nested)
			So(fetchedGroup.CreatedBy, ShouldEqual, "user:test-creator@example.com")
			So(fetchedGroup.CreatedTS.Unix(), ShouldEqual, TestCreatedTS.Unix())
			So(fetchedGroup.ModifiedBy, ShouldEqual, "user:someone@example.com")
			So(fetchedGroup.ModifiedTS.Unix(), ShouldEqual, TestCreatedTS.Unix())
			So(fetchedGroup.AuthDBRev, ShouldEqual, 11)
			So(fetchedGroup.AuthDBPrevRev, ShouldEqual, 1)
		})

		Convey("updates AuthDB revision only on successful write", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)
			So(datastore.Put(ctx, EmptyAuthGroup(ctx, "new-owner-group")), ShouldBeNil)
			So(datastore.Put(ctx, EmptyAuthGroup(ctx, "new-nested-group")), ShouldBeNil)

			// Update a group, should succeed and bump AuthDB revision.
			group.Description = "updated description"
			group.Owners = "new-owner-group"
			group.Members = []string{"user:updated@example.com"}
			group.Globs = []string{"user:*@updated.com"}
			group.Nested = []string{"new-nested-group"}

			updatedGroup, err := UpdateAuthGroup(ctx, group, nil, etag)
			So(err, ShouldBeNil)
			So(updatedGroup.AuthDBRev, ShouldEqual, 11)
			So(updatedGroup.AuthDBPrevRev, ShouldEqual, 1)

			state, err := GetReplicationState(ctx)
			So(err, ShouldBeNil)
			So(state.AuthDBRev, ShouldEqual, 11)
			tasks := taskScheduler.Tasks()
			So(tasks, ShouldHaveLength, 2)
			processChangeTask := tasks[0]
			So(processChangeTask.Class, ShouldEqual, "process-change-task")
			So(processChangeTask.Payload, ShouldResembleProto, &taskspb.ProcessChangeTask{AuthDbRev: 11})
			replicationTask := tasks[1]
			So(replicationTask.Class, ShouldEqual, "replication-task")
			So(replicationTask.Payload, ShouldResembleProto, &taskspb.ReplicationTask{AuthDbRev: 11})

			// Update a group, should fail (due to bad etag) and *not* bump AuthDB revision.
			_, err = UpdateAuthGroup(ctx, group, nil, "bad-etag")
			So(err, ShouldBeError)

			state, err = GetReplicationState(ctx)
			So(err, ShouldBeNil)
			So(state.AuthDBRev, ShouldEqual, 11)
			So(taskScheduler.Tasks(), ShouldHaveLength, 2)
		})

		Convey("creates historical group entities", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)
			So(datastore.Put(ctx, EmptyAuthGroup(ctx, "new-owner-group")), ShouldBeNil)
			So(datastore.Put(ctx, EmptyAuthGroup(ctx, "new-nested-group")), ShouldBeNil)

			// Update a group, should succeed and bump AuthDB revision.
			group.Description = "updated description"
			group.Owners = "new-owner-group"
			group.Members = []string{"user:updated@example.com"}
			group.Globs = []string{"user:*@updated.com"}
			group.Nested = []string{"new-nested-group"}

			_, err := UpdateAuthGroup(ctx, group, nil, etag)
			So(err, ShouldBeNil)

			entities, err := GetAllDatastoreEntities(ctx, "AuthGroupHistory", HistoricalRevisionKey(ctx, 11))
			So(err, ShouldBeNil)
			So(entities, ShouldHaveLength, 1)
			historicalEntity := entities[0]
			So(GetDatastoreKey(historicalEntity).String(), ShouldEqual, "dev~app::/AuthGlobalConfig,\"root\"/Rev,11/AuthGroupHistory,\"foo\"")
			So(GetStringProp(historicalEntity, "description"), ShouldEqual, group.Description)
			So(GetStringProp(historicalEntity, "owners"), ShouldEqual, group.Owners)
			So(GetStringSliceProp(historicalEntity, "members"), ShouldResemble, group.Members)
			So(GetStringSliceProp(historicalEntity, "globs"), ShouldResemble, group.Globs)
			So(GetStringSliceProp(historicalEntity, "nested"), ShouldResemble, group.Nested)
			So(GetStringProp(historicalEntity, "created_by"), ShouldEqual, "user:test-creator@example.com")
			So(GetTimeProp(historicalEntity, "created_ts").Unix(), ShouldEqual, TestCreatedTS.Unix())
			So(GetStringProp(historicalEntity, "modified_by"), ShouldEqual, "user:someone@example.com")
			So(GetTimeProp(historicalEntity, "modified_ts").Unix(), ShouldEqual, TestCreatedTS.Unix())
			So(GetInt64Prop(historicalEntity, "auth_db_rev"), ShouldEqual, 11)
			So(GetProp(historicalEntity, "auth_db_prev_rev"), ShouldEqual, 1)
			So(GetBoolProp(historicalEntity, "auth_db_deleted"), ShouldBeFalse)
			So(GetStringProp(historicalEntity, "auth_db_change_comment"), ShouldEqual, "Go pRPC API")
			So(GetStringProp(historicalEntity, "auth_db_app_version"), ShouldEqual, "test-version")

			// Check no properties are indexed.
			for k := range historicalEntity {
				So(IsPropIndexed(historicalEntity, k), ShouldBeFalse)
			}
		})

		Convey("cyclic dependencies", func() {
			// Use admin creds for simplicity.
			ctx := auth.WithState(ctx, &authtest.FakeState{
				Identity:       "user:someone@example.com",
				IdentityGroups: []string{AdminGroup},
			})

			// Initial state is a tree with 4 groups like this:
			//
			//      A
			//     / \
			//    B1 B2
			//   /
			//  C
			//
			a := EmptyAuthGroup(ctx, "A")
			a.Nested = []string{"B1", "B2"}
			b1 := EmptyAuthGroup(ctx, "B1")
			b1.Nested = []string{"C"}
			b2 := EmptyAuthGroup(ctx, "B2")
			c := EmptyAuthGroup(ctx, "C")
			So(datastore.Put(ctx, []*AuthGroup{a, b1, b2, c}), ShouldBeNil)

			Convey("self-reference", func() {
				//   A
				//  /
				// A
				a.Nested = []string{"A"}

				_, err := UpdateAuthGroup(ctx, a, &fieldmaskpb.FieldMask{Paths: []string{"nested"}}, "")
				So(err, ShouldErrLike, "groups can not have cyclic dependencies: A -> A.")
			})

			Convey("cycle of length 2", func() {
				//   A
				//  /
				// B2
				//  \
				//   A
				b2.Nested = []string{"A"}

				_, err := UpdateAuthGroup(ctx, b2, &fieldmaskpb.FieldMask{Paths: []string{"nested"}}, "")
				So(err, ShouldErrLike, "groups can not have cyclic dependencies: B2 -> A -> B2.")
			})

			Convey("cycle of length 3", func() {
				//   A
				//  /
				// B1
				//  \
				//   C
				//  /
				// A
				c.Nested = []string{"A"}

				_, err := UpdateAuthGroup(ctx, c, &fieldmaskpb.FieldMask{Paths: []string{"nested"}}, "")
				So(err, ShouldErrLike, "groups can not have cyclic dependencies: C -> A -> B1 -> C.")
			})

			Convey("cycle not at root", func() {
				//   B1
				//  /
				// C
				//  \
				//   B1
				c.Nested = []string{"B1"}

				_, err := UpdateAuthGroup(ctx, c, &fieldmaskpb.FieldMask{Paths: []string{"nested"}}, "")
				So(err, ShouldErrLike, "groups can not have cyclic dependencies: C -> B1 -> C.")
			})

			Convey("diamond shape", func() {
				//      A
				//     / \
				//    B1 B2
				//     \ /
				//      C
				b2.Nested = []string{"C"}

				_, err := UpdateAuthGroup(ctx, b2, &fieldmaskpb.FieldMask{Paths: []string{"nested"}}, "")
				So(err, ShouldBeNil)
			})
		})
	})
}

func TestingDeleteAuthGroup(t *testing.T) {
	t.Parallel()

	Convey("DeleteAuthGroup", t, func() {
		ctx := auth.WithState(memory.Use(context.Background()), &authtest.FakeState{
			Identity:       "user:someone@example.com",
			IdentityGroups: []string{AdminGroup},
		})
		ctx = clock.Set(ctx, testclock.New(TestCreatedTS))
		ctx = info.SetImageVersion(ctx, "test-version")
		ctx, taskScheduler := tq.TestingContext(txndefer.FilterRDS(ctx), nil)

		// A test group to be put in Datastore for deletion.
		group := TestAuthGroup(ctx, "foo")
		group.Owners = "foo"
		group.AuthDBRev = 0
		group.AuthDBPrevRev = 0

		// Etag to use for the group, derived from the last-modified time.
		etag := `W/"MjAyMS0wOC0xNlQxMjoyMDowMFo="`

		Convey("can't delete the admin group", func() {
			err := DeleteAuthGroup(ctx, AdminGroup, "")
			So(err, ShouldEqual, ErrPermissionDenied)
		})

		Convey("can't delete external group", func() {
			group.ID = "mdb/foo"
			So(datastore.Put(ctx, group), ShouldBeNil)
			err := DeleteAuthGroup(ctx, group.ID, "")
			So(err, ShouldErrLike, "cannot delete external group")
		})

		Convey("can't delete if not an owner or admin", func() {
			ctx := auth.WithState(memory.Use(context.Background()), &authtest.FakeState{
				Identity: "user:someone@example.com",
			})
			So(datastore.Put(ctx, group), ShouldBeNil)
			err := DeleteAuthGroup(ctx, group.ID, "")
			So(err, ShouldEqual, ErrPermissionDenied)
		})

		Convey("can't delete if etag doesn't match", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)
			err := DeleteAuthGroup(ctx, group.ID, "bad-etag")
			So(err, ShouldErrLike, ErrConcurrentModification)
		})

		Convey("group name that doesn't exist", func() {
			err := DeleteAuthGroup(ctx, "non-existent-group", "")
			So(err, ShouldEqual, datastore.ErrNoSuchEntity)
		})

		Convey("can't delete if group owns another group", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)

			ownedGroup := TestAuthGroup(ctx, "owned")
			ownedGroup.Owners = group.ID
			So(datastore.Put(ctx, ownedGroup), ShouldBeNil)

			err := DeleteAuthGroup(ctx, group.ID, "")
			So(err, ShouldErrLike, ErrReferencedEntity)
			So(err, ShouldErrLike, "this group is referenced by other groups: [owned]")
		})

		Convey("can't delete if group is nested by group", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)

			nestingGroup := TestAuthGroup(ctx, "nester")
			nestingGroup.Nested = []string{group.ID}
			So(datastore.Put(ctx, nestingGroup), ShouldBeNil)

			err := DeleteAuthGroup(ctx, group.ID, "")
			So(err, ShouldErrLike, ErrReferencedEntity)
			So(err, ShouldErrLike, "this group is referenced by other groups: [nester]")
		})

		Convey("successfully deletes from datastore and updates AuthDB", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)
			err := DeleteAuthGroup(ctx, group.ID, etag)
			So(err, ShouldBeNil)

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
		})

		Convey("creates historical group entities", func() {
			So(datastore.Put(ctx, group), ShouldBeNil)
			err := DeleteAuthGroup(ctx, group.ID, "")
			So(err, ShouldBeNil)

			entities, err := GetAllDatastoreEntities(ctx, "AuthGroupHistory", HistoricalRevisionKey(ctx, 1))
			So(err, ShouldBeNil)
			So(entities, ShouldHaveLength, 1)
			historicalEntity := entities[0]
			So(GetDatastoreKey(historicalEntity).String(), ShouldEqual, "dev~app::/AuthGlobalConfig,\"root\"/Rev,1/AuthGroupHistory,\"foo\"")
			So(GetStringProp(historicalEntity, "description"), ShouldEqual, group.Description)
			So(GetStringProp(historicalEntity, "owners"), ShouldEqual, group.Owners)
			So(GetStringSliceProp(historicalEntity, "members"), ShouldResemble, group.Members)
			So(GetStringSliceProp(historicalEntity, "globs"), ShouldResemble, group.Globs)
			So(GetStringSliceProp(historicalEntity, "nested"), ShouldResemble, group.Nested)
			So(GetStringProp(historicalEntity, "modified_by"), ShouldEqual, "user:someone@example.com")
			So(GetTimeProp(historicalEntity, "modified_ts").Unix(), ShouldEqual, TestCreatedTS.Unix())
			So(GetInt64Prop(historicalEntity, "auth_db_rev"), ShouldEqual, 1)
			So(GetProp(historicalEntity, "auth_db_prev_rev"), ShouldBeNil)
			So(GetBoolProp(historicalEntity, "auth_db_deleted"), ShouldBeTrue)
			So(GetStringProp(historicalEntity, "auth_db_change_comment"), ShouldEqual, "Go pRPC API")
			So(GetStringProp(historicalEntity, "auth_db_app_version"), ShouldEqual, "test-version")

			// Check no properties are indexed.
			for k := range historicalEntity {
				So(IsPropIndexed(historicalEntity, k), ShouldBeFalse)
			}
		})
	})
}
