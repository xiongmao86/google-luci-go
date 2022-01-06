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
	"testing"

	_ "go.chromium.org/luci/gae/service/datastore/crbug1242998safeget"

	. "github.com/smartystreets/goconvey/convey"
)

func TestSubgraphOperations(t *testing.T) {
	t.Parallel()

	Convey("Testing addNode", t, func() {
		subgraph := &Subgraph{
			Nodes:     []*SubgraphNode{},
			nodesToID: map[string]int{},
			edges:     map[int]map[EdgeTag][]int{},
		}

		Convey("Testing adding group.", func() {
			testGroup := "test-group"
			nodeID, placed := subgraph.addNode(Group, testGroup)
			So(nodeID, ShouldEqual, 0)
			So(placed, ShouldBeTrue)
		})
		Convey("Testing adding user.", func() {
			testUser := "user:m1@example.com"
			nodeID, placed := subgraph.addNode(Identity, testUser)
			So(nodeID, ShouldEqual, 0)
			So(placed, ShouldBeTrue)
		})
		Convey("Testing adding glob.", func() {
			testGlob := "user:*@example.com"
			nodeID, placed := subgraph.addNode(Glob, testGlob)
			So(nodeID, ShouldEqual, 0)
			So(placed, ShouldBeTrue)
		})

		Convey("Testing adding same node.", func() {
			testGroup := "test-group"
			nodeID, placed := subgraph.addNode(Group, testGroup)
			So(nodeID, ShouldEqual, 0)
			So(placed, ShouldBeTrue)
			nodeID, placed = subgraph.addNode(Group, testGroup)
			So(nodeID, ShouldEqual, 0)
			So(placed, ShouldBeFalse)
		})

	})

	Convey("Testing addEdge", t, func() {
		testGlob := "user:*@example.com"
		testGroup0 := "test-group-0"
		testUser := "user:m1@example.com"
		testGroup1 := "test-group-1"
		testGroup2 := "test-group-2"
		testGroup3 := "test-group-3"
		testGroup4 := "test-group-4"

		subgraph := &Subgraph{
			Nodes: []*SubgraphNode{
				{
					Kind:  Glob,
					Value: testGlob,
				},
				{
					Kind:  Group,
					Value: testGroup0,
				},
				{
					Kind:  Identity,
					Value: testUser,
				},
				{
					Kind:  Group,
					Value: testGroup1,
				},
				{
					Kind:  Group,
					Value: testGroup2,
				},
				{
					Kind:  Group,
					Value: testGroup3,
				},
				{
					Kind:  Group,
					Value: testGroup4,
				},
			},
		}

		Convey("Testing basic edge adding.", func() {
			So(subgraph.addEdge(-1, In, 0), ShouldBeFalse)
			So(subgraph.addEdge(0, In, 23), ShouldBeFalse)
			So(subgraph.addEdge(0, In, 1), ShouldBeTrue)
			So(subgraph.addEdge(2, Owns, 1), ShouldBeTrue)
			expectedSubgraph := &Subgraph{
				edges: map[int]map[EdgeTag][]int{
					0: {
						In: {1},
					},
					2: {
						Owns: {1},
					},
				},
			}
			So(subgraph.edges, ShouldResemble, expectedSubgraph.edges)
		})

		// Make sure that the order that of the edges stays consistent and is predictable.
		Convey("Testing stability.", func() {
			subgraph.addEdge(0, In, 5)
			subgraph.addEdge(0, In, 3)
			subgraph.addEdge(0, In, 6)
			subgraph.addEdge(0, In, 1)
			subgraph.addEdge(0, In, 2)
			subgraph.addEdge(2, Owns, 6)
			subgraph.addEdge(2, Owns, 0)
			subgraph.addEdge(2, Owns, 3)
			expectedSubgraph := &Subgraph{
				edges: map[int]map[EdgeTag][]int{
					0: {
						In: {1, 2, 3, 5, 6},
					},
					2: {
						Owns: {0, 3, 6},
					},
				},
			}
			So(subgraph.edges, ShouldResemble, expectedSubgraph.edges)
		})
	})
}
