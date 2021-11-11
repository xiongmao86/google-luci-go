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

package model

import (
	"context"
	"testing"
	"time"

	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	_ "go.chromium.org/luci/gae/service/datastore/crbug1242998safeget"

	. "github.com/smartystreets/goconvey/convey"
)

func TestGraph(t *testing.T) {
	t.Parallel()

	Convey("Testing Graph Build", t, func() {
		ctx := memory.Use(context.Background())

		authGroups := make([]*AuthGroup, 5)

		authGroup0 := testAuthGroup(ctx, "test-auth-group-0", []string{
			"user:a@example.com",
			"user:b@example.com",
		})

		authGroup1 := testAuthGroup(ctx, "test-auth-group-1", []string{
			"user:c@example.com",
		})

		authGroup2 := testAuthGroup(ctx, "test-auth-group-2", []string{
			"user:b@example.com",
		})

		nestedAuthGroup0 := testAuthGroup(ctx, "nested-test-auth-group-0", []string{})

		nestedAuthGroup01 := &AuthGroup{
			AuthVersionedEntityMixin: AuthVersionedEntityMixin{},
			Kind:                     "AuthGroup",
			ID:                       "test-group-nest-2",
			Parent:                   RootKey(ctx),
			Members:                  []string{"user:b@example.com"},
			Globs:                    []string{},
			Nested: []string{
				"test-auth-group-2",
			},
			Description: "",
			Owners:      "",
			CreatedTS:   time.Date(2020, time.August, 16, 15, 20, 0, 0, time.UTC),
			CreatedBy:   "",
		}

		authGroups[0] = authGroup0
		authGroups[1] = authGroup1
		authGroups[2] = authGroup2
		authGroups[3] = nestedAuthGroup0
		authGroups[4] = nestedAuthGroup01
		datastore.Put(ctx, authGroups)

		graph, err := RetrieveSubgraph(ctx, "user:b@example.com")
		So(err, ShouldBeNil)

		expectedGraph := &Graph{
			Nodes: []Node{
				{
					Name: "test-auth-group-0",
					ID:   NodeIndex(0),
				},
				{
					Name: "test-auth-group-2",
					ID:   NodeIndex(1),
				},
				{
					Name: "test-group-nest-2",
					ID:   NodeIndex(2),
				},
				{
					Name: "nested-test-auth-group-0",
					ID:   NodeIndex(3),
				},
			},
		}

		So(graph, ShouldResemble, expectedGraph)
	})
}
