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
		So(err, ShouldEqual, errors.New("invalid principal given"))
	})
}

func TestGraphQueries(t *testing.T) {
	t.Parallel()

	// 	// Convey("Testing Graph Build with user query.", t, func() {
	// 	// 	ctx := memory.Use(context.Background())

	// 	// 	authGroups := make([]*AuthGroup, 5)

	// 	// 	authGroup0 := testAuthGroup(ctx, "test-auth-group-0", []string{
	// 	// 		"user:a@example.com",
	// 	// 		"user:b@example.com",
	// 	// 	})

	// 	// 	authGroup1 := testAuthGroup(ctx, "test-auth-group-1", []string{
	// 	// 		"user:c@example.com",
	// 	// 	})

	// 	// 	authGroup2 := testAuthGroup(ctx, "test-auth-group-2", []string{
	// 	// 		"user:b@example.com",
	// 	// 	})

	// 	// 	nestedAuthGroup0 := testAuthGroup(ctx, "nested-test-auth-group-0", nil)

	// 	// 	nestedAuthGroup01 := &AuthGroup{
	// 	// 		AuthVersionedEntityMixin: AuthVersionedEntityMixin{},
	// 	// 		Kind:                     "AuthGroup",
	// 	// 		ID:                       "test-group-nest-2",
	// 	// 		Parent:                   RootKey(ctx),
	// 	// 		Members:                  []string{},
	// 	// 		Globs:                    []string{},
	// 	// 		Nested: []string{
	// 	// 			"test-auth-group-2",
	// 	// 		},
	// 	// 		Description: "",
	// 	// 		Owners:      "",
	// 	// 		CreatedTS:   time.Date(2020, time.August, 16, 15, 20, 0, 0, time.UTC),
	// 	// 		CreatedBy:   "",
	// 	// 	}

	// 	// 	authGroups[0] = authGroup0
	// 	// 	authGroups[1] = authGroup1
	// 	// 	authGroups[2] = authGroup2
	// 	// 	authGroups[3] = nestedAuthGroup0
	// 	// 	authGroups[4] = nestedAuthGroup01
	// 	// 	datastore.Put(ctx, authGroups)

	// 	// 	graph, err := RetrieveSubgraph(ctx, "user:b@example.com")
	// 	// 	So(err, ShouldBeNil)

	// 	// 	expectedGraph := &Graph{
	// 	// 		Nodes: []Node{
	// 	// 			{
	// 	// 				Name:  "nested-test-auth-group-0",
	// 	// 				Index: NodeIndex(0),
	// 	// 			},
	// 	// 			{
	// 	// 				Name:  "test-auth-group-0",
	// 	// 				Index: NodeIndex(1),
	// 	// 			},
	// 	// 			{
	// 	// 				Name:  "test-auth-group-1",
	// 	// 				Index: NodeIndex(2),
	// 	// 			},
	// 	// 			{
	// 	// 				Name:  "test-auth-group-2",
	// 	// 				Index: NodeIndex(3),
	// 	// 			},
	// 	// 			{
	// 	// 				Name:  "test-group-nest-2",
	// 	// 				Index: NodeIndex(4),
	// 	// 			},
	// 	// 			{
	// 	// 				Name:  "user:b@example.com",
	// 	// 				Index: NodeIndex(5),
	// 	// 			},
	// 	// 		},
	// 	// 		AdjList: [][]NodeIndex{
	// 	// 			nil,       // [0][]
	// 	// 			{0},       // [1][]
	// 	// 			nil,       // [2][]
	// 	// 			nil,       // [3][]
	// 	// 			{3},       // [4][]
	// 	// 			{1, 3, 4}, // [5][]
	// 	// 		},
	// 	// 	}

	// 	// 	So(graph.Nodes, ShouldResemble, expectedGraph.Nodes)
	// 	// 	So(graph.AdjList, ShouldResemble, expectedGraph.AdjList)
	// 	// })

	// Test #3
	//
	// This tests whether the graph can be built correctly using a user query.
	// The query is a user and the the only group
	// that the user is found in is "test-group-6". The result should be
	// a tree that includes the root(cjac@example.com) pointing to the group(s)
	// that directly includes it (test-group-6) there should be a tree built
	// from the root including all groups that the query is included in
	// directly and indirectly.
	//
	// Query: user:cjac@example.com
	// Before: http://screen/AHojrjZvKrEjr6U
	// After: http://screen/ASXVd867pDBAmai
	Convey("Testing RetrieveSubgraph with user query nested. Single group includes.", t, func() {
		ctx := memory.Use(context.Background())

		members := []string{"user:cjac@example.com"}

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

		authGroups[6].Members = members

		datastore.Put(ctx, authGroups)

		graph, err := RetrieveSubgraph(ctx, "user:cjac@example.com")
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
					Name:  "user:cjac@example.com",
					Index: NodeIndex(8),
				},
			},
			AdjList: [][]NodeIndex{
				nil,    // [0][]
				{3, 4}, // [1][]
				{1},    // [2][]
				nil,    // [3][]
				nil,    // [4][]
				nil,    // [5][]
				{4, 7}, // [6][]
				{2},    // [7][]
				{6},    // [8][]
			},
			Root: Node{
				Name:  "user:cjac@example.com",
				Index: 8,
			},
		}

		So(graph.Nodes, ShouldResemble, expectedGraph.Nodes)
		So(graph.AdjList, ShouldResemble, expectedGraph.AdjList)
	})

	// Test #4
	//
	// This is the same base graph as Test #3 but testing with a group query
	//
	// Query: test-group-6
	// Before: http://screen/AHojrjZvKrEjr6U
	// After: http://screen/46KftkEjJo2YuYG
	Convey("Testing RetrieveSubgraph with group query nested.", t, func() {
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

		datastore.Put(ctx, authGroups)

		graph, err := RetrieveSubgraph(ctx, "test-group-6")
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
			AdjList: [][]NodeIndex{
				nil,    // [0][]
				{3, 4}, // [1][]
				{1},    // [2][]
				nil,    // [3][]
				nil,    // [4][]
				nil,    // [5][]
				{4, 7}, // [6][]
				{2},    // [7][]
			},
			Root: Node{
				Name:  "test-group-6",
				Index: 6,
			},
		}

		So(graph.Nodes, ShouldResemble, expectedGraph.Nodes)
		So(graph.AdjList, ShouldResemble, expectedGraph.AdjList)
	})

	// Test #5
	//
	// This is the same base graph as Test #3 but testing with user query where user
	// is directly included in multiple groups.
	//
	// Query: user:cjac@example.com
	// Before: http://screen/AHojrjZvKrEjr6U
	// After: http://screen/ASXVd867pDBAmai
	Convey("Testing RetrieveSubgraph with user query nested. Multi group includes.", t, func() {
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

		members := []string{"user:cjac@example.com"}
		authGroups[0].Members = members
		authGroups[4].Members = members
		authGroups[6].Members = members
		datastore.Put(ctx, authGroups)

		graph, err := RetrieveSubgraph(ctx, "user:cjac@example.com")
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
					Name:  "user:cjac@example.com",
					Index: NodeIndex(8),
				},
			},
			AdjList: [][]NodeIndex{
				nil,       // [0][]
				{3, 4},    // [1][]
				{1},       // [2][]
				nil,       // [3][]
				nil,       // [4][]
				nil,       // [5][]
				{4, 7},    // [6][]
				{2},       // [7][]
				{0, 4, 6}, // [8][]
			},
			Root: Node{
				Name:  "user:cjac@example.com",
				Index: 8,
			},
		}

		So(graph.Nodes, ShouldResemble, expectedGraph.Nodes)
		So(graph.AdjList, ShouldResemble, expectedGraph.AdjList)
	})

	Convey("Testing User Query with user that is not included.", t, func() {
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
		datastore.Put(ctx, authGroups)
		graph, err := RetrieveSubgraph(ctx, "user:cjac@example.com")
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
					Name:  "user:cjac@example.com",
					Index: NodeIndex(8),
				},
			},
			AdjList: [][]NodeIndex{
				nil, // [0][]
				nil, // [1][]
				nil, // [2][]
				nil, // [3][]
				nil, // [4][]
				nil, // [5][]
				nil, // [6][]
				nil, // [7][]
				nil, // [8][]
			},
			Root: Node{
				Name:  "user:cjac@example.com",
				Index: 8,
			},
		}

		So(graph.Nodes, ShouldResemble, expectedGraph.Nodes)
		So(graph.AdjList, ShouldResemble, expectedGraph.AdjList)
	})

	// Convey("Testing RetrieveSubgraph with group query.", t, func() {
	// 		ctx := memory.Use(context.Background())

	// 		authGroups := make([]*AuthGroup, 0)

	// 		authGroups = append(authGroups,
	// 			testAuthGroup(ctx, "test-auth-group-0", []string{
	// 				"user:a@example.com",
	// 				"user:b@example.com",
	// 			}),
	// 			testAuthGroup(ctx, "test-auth-group-1", []string{
	// 				"user:c@example.com",
	// 			}),
	// 			testAuthGroup(ctx, "test-auth-group-2", []string{
	// 				"user:b@example.com",
	// 			}),
	// 		)
	// 		datastore.Put(ctx, authGroups)

	//
	// })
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
