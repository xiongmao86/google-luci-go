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
	"go.chromium.org/luci/auth/identity"
)

type EdgeTag string

const (
	OWNS EdgeTag = "OWNS"
	IN   EdgeTag = "IN"
)

// Subgraph is directed multigraph with labeled edges and a designated root node.
// Nodes are assigned integer IDs and edges are stored as a map
// {node_from_id => label => node_to_id}.
type Subgraph struct {
	// All nodes in Subgraph.
	Nodes []*SubgraphNode
	// Mapping of node to it's id within the list of all nodes.
	nodesToID map[string]int
	// All edges present in Subgraph.
	Edges map[int]map[EdgeTag][]int
}

// SubgraphNode represents individual Nodes inside the Subgraph
type SubgraphNode struct {
	// Contains edge connections to this node.
	Edges map[EdgeTag][]int
	// Type of Node, (user, group, bot, etc.).
	identity.Kind
	// Name of node, group-name usually.
	Value string
}

// addNode adds the given node if not present.
//
// returns nodeID if present or if added. returns -1 if node is not
// found in main group graph.
func (s *Subgraph) addNode(graph *Graph, groupName string) (int, bool) {

	// If Node is already present.
	if _, ok := s.nodesToID[groupName]; ok {
		return s.nodesToID[groupName], false
	}

	// If node is not found in main graph.
	if _, ok := graph.groups[groupName]; !ok {
		return -1, false
	}

	sNode := &SubgraphNode{
		Edges: map[EdgeTag][]int{},
		Value: groupName,
	}

	s.Nodes = append(s.Nodes, sNode)

	// return id of node?
	s.nodesToID[groupName] = len(s.Nodes) - 1

	s.Edges[s.nodesToID[groupName]] = map[EdgeTag][]int{}

	return s.nodesToID[groupName], true
}

// addEdge adds an edge from(nodeID) to(nodeID) with the relation
// denoting whether the from node owns or is in the to node.
//
// returns true if the edge was successfully added. returns false
// if the edge was not added.
func (s *Subgraph) addEdge(from int, relation EdgeTag, to int) bool {
	if from < 0 || from >= len(s.Nodes) {
		return false
	}
	if to < 0 || to >= len(s.Nodes) {
		return false
	}

	// Edge is already present.
	if _, ok := s.Edges[from][relation]; ok {
		return false
	}

	// Specific node edges map.
	s.Nodes[from].Edges[relation] = append(s.Nodes[from].Edges[relation], to)

	if s.Edges[from] == nil {
		s.Edges[from] = map[EdgeTag][]int{}
	}

	// All edges map.
	s.Edges[from][relation] = append(s.Edges[from][relation], to)

	return true
}
