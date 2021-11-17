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
	"fmt"
	"testing"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	_ "go.chromium.org/luci/gae/service/datastore/crbug1242998safeget"

	. "github.com/smartystreets/goconvey/convey"
)

func TestGraphBuilding(t *testing.T) {
	t.Parallel()

	Convey("Testing Graph Building with Group principal.", t, func() {
		ctx := memory.Use(context.Background())

		authGroups := GraphToGroups(ctx, [][]NodeIndex{
			{},     // 0
			{2, 5}, // 1
			{7},    // 2
			{1},    // 3
			{1, 6}, // 4
			nil,    // 5
			nil,    // 6
			{5, 6}, // 7
		})

		query := Query{
			Principal: "test-group-0",
			Kind:      identity.Anonymous,
		}

		datastore.Put(ctx, authGroups)

		actualGraph, err := InitializeGraph(ctx, query.Principal)

		So(err, ShouldBeNil)

		expectedGroups, err := GetAllAuthGroups(ctx)
		So(err, ShouldBeNil)

		expectedGraph := &Graph{
			Nodes: []Node{
				{
					Name:  "test-group-0",
					Index: NodeIndex(0),
				},
				{
					Name:  "test-group-1",
					Index: NodeIndex(1),
				},
				{
					Name:  "test-group-2",
					Index: NodeIndex(2),
				},
				{
					Name:  "test-group-3",
					Index: NodeIndex(3),
				},
				{
					Name:  "test-group-4",
					Index: NodeIndex(4),
				},
				{
					Name:  "test-group-5",
					Index: NodeIndex(5),
				},
				{
					Name:  "test-group-6",
					Index: NodeIndex(6),
				},
				{
					Name:  "test-group-7",
					Index: NodeIndex(7),
				},
			},
			NodesByName: map[string]NodeIndex{
				"test-group-0": 0,
				"test-group-1": 1,
				"test-group-2": 2,
				"test-group-3": 3,
				"test-group-4": 4,
				"test-group-5": 5,
				"test-group-6": 6,
				"test-group-7": 7,
			},
			NestedIndexes: map[string][]string{
				"test-group-1": {"test-group-3", "test-group-4"},
				"test-group-2": {"test-group-1"},
				"test-group-5": {"test-group-1", "test-group-7"},
				"test-group-6": {"test-group-4", "test-group-7"},
				"test-group-7": {"test-group-2"},
			},
			AdjList: nil,
			Groups:  expectedGroups,
			Query:   query,
			Root: Node{
				Name:  query.Principal,
				Index: 0,
			},
		}

		So(actualGraph, ShouldResemble, expectedGraph)

	})

	Convey("Testing Graph Building with User principal.", t, func() {
		ctx := memory.Use(context.Background())

		query := Query{
			Principal: "user:test-user@example.com",
			Kind:      identity.User,
		}

		authGroups := GraphToGroups(ctx, [][]NodeIndex{
			{},     // 0
			{2, 5}, // 1
			{7},    // 2
			{1},    // 3
			{1, 6}, // 4
			nil,    // 5
			nil,    // 6
			{5, 6}, // 7
		})

		datastore.Put(ctx, authGroups)
		actualGraph, err := InitializeGraph(ctx, query.Principal)

		So(err, ShouldBeNil)

		expectedGroups, err := GetAllAuthGroups(ctx)
		So(err, ShouldBeNil)

		expectedGraph := &Graph{
			Nodes: []Node{
				{
					Name:  "test-group-0",
					Index: NodeIndex(0),
				},
				{
					Name:  "test-group-1",
					Index: NodeIndex(1),
				},
				{
					Name:  "test-group-2",
					Index: NodeIndex(2),
				},
				{
					Name:  "test-group-3",
					Index: NodeIndex(3),
				},
				{
					Name:  "test-group-4",
					Index: NodeIndex(4),
				},
				{
					Name:  "test-group-5",
					Index: NodeIndex(5),
				},
				{
					Name:  "test-group-6",
					Index: NodeIndex(6),
				},
				{
					Name:  "test-group-7",
					Index: NodeIndex(7),
				},
				{
					Name:  "user:test-user@example.com",
					Index: NodeIndex(8),
				},
			},
			NodesByName: map[string]NodeIndex{
				"test-group-0":               0,
				"test-group-1":               1,
				"test-group-2":               2,
				"test-group-3":               3,
				"test-group-4":               4,
				"test-group-5":               5,
				"test-group-6":               6,
				"test-group-7":               7,
				"user:test-user@example.com": 8,
			},
			NestedIndexes: map[string][]string{
				"test-group-1": {"test-group-3", "test-group-4"},
				"test-group-2": {"test-group-1"},
				"test-group-5": {"test-group-1", "test-group-7"},
				"test-group-6": {"test-group-4", "test-group-7"},
				"test-group-7": {"test-group-2"},
			},
			AdjList: nil,
			Groups:  expectedGroups,
			Query:   query,
			Root: Node{
				Name:  "user:test-user@example.com",
				Index: 8,
			},
		}

		So(actualGraph, ShouldResemble, expectedGraph)
	})

	Convey("Testing Graph Building with no principal.", t, func() {
		ctx := memory.Use(context.Background())

		authGroups := GraphToGroups(ctx, [][]NodeIndex{
			{},     // 0
			{2, 5}, // 1
			{7},    // 2
			{1},    // 3
			{1, 6}, // 4
			nil,    // 5
			nil,    // 6
			{5, 6}, // 7
		})

		query := Query{}

		datastore.Put(ctx, authGroups)
		_, err := InitializeGraph(ctx, query.Principal)
		So(err.Error(), ShouldResemble, errors.New("invalid principal given.").Error())
	})
}

// GraphToGroups creates a slice of AuthGroups based on a given
// adjacency list mapping the given node index i -> subgroups(nested)
func GraphToGroups(ctx context.Context, graph [][]NodeIndex) []*AuthGroup {
	authGroups := make([]*AuthGroup, len(graph))
	for i, nestedIndexes := range graph {
		authGroups[i] = &AuthGroup{
			Kind:                     "AuthGroup",
			ID:                       fmt.Sprintf("test-group-%d", i),
			Parent:                   RootKey(ctx),
			AuthVersionedEntityMixin: testAuthVersionedEntityMixin(),
			Members:                  []string{},
			Globs:                    []string{"user:*@example.com"},
			Nested: func(nestedIndexes []NodeIndex) []string {
				nested := make([]string, 0)
				if len(nestedIndexes) > 0 {
					for _, nIndex := range nestedIndexes {
						nested = append(nested, fmt.Sprintf("test-group-%d", nIndex))
					}
				}

				return nested
			}(nestedIndexes),
			Description: fmt.Sprintf("This is a test auth group test-group-%d.", i),
			Owners:      fmt.Sprintf("owners-test-group-%d", i),
			CreatedTS:   testCreatedTS,
			CreatedBy:   "user:test-creator@example.com",
		}
	}
	return authGroups
}
