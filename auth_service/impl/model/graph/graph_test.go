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

package graph

import (
	"context"
	"fmt"
	"testing"
	"time"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/gae/impl/memory"
	_ "go.chromium.org/luci/gae/service/datastore/crbug1242998safeget"

	. "github.com/smartystreets/goconvey/convey"
)

////////////////////////////////////////////////////////////////////////////////////////
// Helper functions for tests.
var (
	testCreatedTS  = time.Date(2020, time.August, 16, 15, 20, 0, 0, time.UTC)
	testModifiedTS = time.Date(2021, time.August, 16, 12, 20, 0, 0, time.UTC)
)

func testAuthGroup(ctx context.Context, name string, members []string) *model.AuthGroup {
	if members == nil {
		members = []string{
			fmt.Sprintf("user:%s-m1@example.com", name),
			fmt.Sprintf("user:%s-m2@example.com", name),
		}
	}
	return &model.AuthGroup{
		Kind:                     "AuthGroup",
		ID:                       name,
		Parent:                   model.RootKey(ctx),
		AuthVersionedEntityMixin: testAuthVersionedEntityMixin(),
		Members:                  members,
		Globs:                    []string{"user:*@example.com"},
		Nested:                   []string{"nested-" + name},
		Description:              fmt.Sprintf("This is a test auth group %q.", name),
		Owners:                   "owners-" + name,
		CreatedTS:                testCreatedTS,
		CreatedBy:                "user:test-creator@example.com",
	}
}

func testAuthVersionedEntityMixin() model.AuthVersionedEntityMixin {
	return model.AuthVersionedEntityMixin{
		ModifiedTS:    testModifiedTS,
		ModifiedBy:    "user:test-modifier@example.com",
		AuthDBRev:     1337,
		AuthDBPrevRev: 1336,
	}
}

func testAuthGroups(ctx context.Context, num int) []*model.AuthGroup {
	testGroups := make([]*model.AuthGroup, num)
	for i := 0; i < num; i++ {
		testGroups[i] = testAuthGroup(ctx, fmt.Sprintf("test-group-%d", i), []string{})
	}
	return testGroups
}

////////////////////////////////////////////////////////////////////////////////////////

func TestGraphBuilding(t *testing.T) {
	t.Parallel()

	Convey("Testing basic Graph Building.", t, func() {
		ctx := memory.Use(context.Background())

		authGroups := testAuthGroups(ctx, 8)
		authGroups = append(authGroups, testAuthGroup(ctx, "test-group-8", []string{"test-user-1", "test-user-2"}))
		authGroups[1].Globs = append(authGroups[1].Globs, "user:*@tester.com")
		authGroups[2].Members = []string{"test-user-1", "test-user-2"}

		actualGraph, err := NewGraph(authGroups)

		So(err, ShouldBeNil)

		expectedGraph := &Graph{
			groups: map[string]*groupNode{
				"test-group-0": {
					group:    testAuthGroup(ctx, "test-group-0", []string{}),
					includes: []*groupNode{},
					included: []*groupNode{},
				},
				"test-group-1": {
					group:    testAuthGroup(ctx, "test-group-1", []string{}),
					includes: []*groupNode{},
					included: []*groupNode{},
				},
				"test-group-2": {
					group:    testAuthGroup(ctx, "test-group-2", []string{"test-user-1", "test-user-2"}),
					includes: []*groupNode{},
					included: []*groupNode{},
				},
				"test-group-3": {
					group:    testAuthGroup(ctx, "test-group-3", []string{}),
					includes: []*groupNode{},
					included: []*groupNode{},
				},
				"test-group-4": {
					group:    testAuthGroup(ctx, "test-group-4", []string{}),
					includes: []*groupNode{},
					included: []*groupNode{},
				},
				"test-group-5": {
					group:    testAuthGroup(ctx, "test-group-5", []string{}),
					includes: []*groupNode{},
					included: []*groupNode{},
				},
				"test-group-6": {
					group:    testAuthGroup(ctx, "test-group-6", []string{}),
					includes: []*groupNode{},
					included: []*groupNode{},
				},
				"test-group-7": {
					group:    testAuthGroup(ctx, "test-group-7", []string{}),
					includes: []*groupNode{},
					included: []*groupNode{},
				},
				"test-group-8": {
					group:    testAuthGroup(ctx, "test-group-8", []string{"test-user-1", "test-user-2"}),
					includes: []*groupNode{},
					included: []*groupNode{},
				},
			},
			globs: []identity.Glob{
				identity.Glob("user:*@example.com"),
				identity.Glob("user:*@tester.com"),
			},
			membersIndex: map[identity.Identity][]string{
				identity.Identity("test-user-1"): {"test-group-2", "test-group-8"},
				identity.Identity("test-user-2"): {"test-group-2", "test-group-8"},
			},
			globsIndex: map[identity.Glob][]string{
				identity.Glob("user:*@example.com"): {"test-group-0", "test-group-1", "test-group-2", "test-group-3", "test-group-4", "test-group-5", "test-group-6", "test-group-7", "test-group-8"},
				identity.Glob("user:*@tester.com"):  {"test-group-1"},
			},
		}
		expectedGraph.groups["test-group-1"].group.Globs = append(expectedGraph.groups["test-group-1"].group.Globs, "user:*@tester.com")

		So(actualGraph, ShouldResemble, expectedGraph)
	})
}

func TestListGroup(t *testing.T) {
	t.Parallel()

	Convey("Testing ListGroup", t, func() {
		ctx := memory.Use(context.Background())

		authGroups := testAuthGroups(ctx, 3)

		authGroups[0].Nested = []string{"test-group-1", "test-group-2"}
		authGroups[0].Members = []string{"test-user-92", "test-user-31"}
		authGroups[0].Globs = append(authGroups[0].Globs, "user:*@test-glob.com")

		expectedGroupListing := &GroupListing{
			Members: []string{
				"test-user-92",
				"test-user-31",
			},
			Globs: []string{
				"user:*@example.com",
				"user:*@test-glob.com",
			},
			Nested: []string{
				"test-group-1",
				"test-group-2",
			},
		}

		graph, err := NewGraph(authGroups)

		So(err, ShouldBeNil)

		actualGroupListing, err := graph.ListGroup("test-group-0")

		So(err, ShouldBeNil)

		So(actualGroupListing, ShouldResemble, expectedGroupListing)

		_, err = graph.ListGroup("not-real-group")

		So(err.Error(), ShouldContainSubstring, "Group not present in groups graph.")
	})
}
