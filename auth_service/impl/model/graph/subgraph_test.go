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
	"testing"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/gae/impl/memory"

	_ "go.chromium.org/luci/gae/service/datastore/crbug1242998safeget"

	. "github.com/smartystreets/goconvey/convey"
)

func TestSubgraphOperations(t *testing.T) {
	t.Parallel()

	Convey("Testing addNode", t, func() {
		ctx := memory.Use(context.Background())
		groupName := "test-group-0"
		authGroupPtr := testAuthGroup(ctx, groupName, []string{})

		graph := &Graph{
			groups:       map[string]*groupNode{},
			globs:        []identity.Glob{},
			membersIndex: map[identity.Identity][]string{},
			globsIndex:   map[identity.Glob][]string{},
		}

		subgraph := &Subgraph{
			Nodes:     []*SubgraphNode{},
			nodesToId: map[string]int{},
			Edges:     map[int]map[EdgeTag][]int{},
		}

		node_id, placed := subgraph.addNode(graph, groupName)

		// group was not found in base group graph.
		So(node_id, ShouldEqual, -1)
		So(placed, ShouldEqual, false)

		graph.groups[groupName] = &groupNode{
			group:    authGroupPtr,
			includes: []*groupNode{},
			included: []*groupNode{},
		}

		// Node placement should be valid hence the "true".
		node_id, placed = subgraph.addNode(graph, groupName)
		So(node_id, ShouldEqual, 0)
		So(placed, ShouldEqual, true)

		// Node is present in subgraph already.
		node_id, placed = subgraph.addNode(graph, groupName)
		So(node_id, ShouldEqual, 0)
		So(placed, ShouldEqual, false)
	})

	Convey("Testing addEdge", t, func() {
		groupName0 := "test-group-0"
		groupName1 := "test-group-1"

		subgraph := &Subgraph{
			Nodes: []*SubgraphNode{
				{
					Edges: map[EdgeTag][]int{},
					Kind:  "",
					Value: groupName0,
				},
				{
					Edges: map[EdgeTag][]int{},
					Kind:  "",
					Value: groupName1,
				},
			},
			nodesToId: make(map[string]int, 0),
			Edges:     map[int]map[EdgeTag][]int{},
		}

		So(subgraph.addEdge(-1, IN, 0), ShouldBeFalse)
		So(subgraph.addEdge(0, IN, 23), ShouldBeFalse)

		So(subgraph.addEdge(0, IN, 1), ShouldBeTrue)

		expectedNodeEdgeMap := map[EdgeTag][]int{}
		expectedNodeEdgeMap[IN] = []int{1}

		expectedFullEdgeMap := map[int]map[EdgeTag][]int{}
		expectedFullEdgeMap[0] = map[EdgeTag][]int{}
		expectedFullEdgeMap[0][IN] = append(expectedFullEdgeMap[0][IN], 1)

		So(subgraph.Nodes[0].Edges, ShouldResemble, expectedNodeEdgeMap)
		So(subgraph.Edges, ShouldResemble, expectedFullEdgeMap)

		So(subgraph.addEdge(0, IN, 1), ShouldBeFalse)
	})
}
