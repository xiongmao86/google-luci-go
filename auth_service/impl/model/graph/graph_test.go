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

	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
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

	Convey("Testing Graph Building with Group principal.", t, func() {
		ctx := memory.Use(context.Background())

		authGroups := testAuthGroups(ctx, 8)

		So(datastore.Put(ctx, authGroups), ShouldBeNil)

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
					group:    testAuthGroup(ctx, "test-group-2", []string{}),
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
			},
		}

		So(actualGraph, ShouldResemble, expectedGraph)
	})
}
