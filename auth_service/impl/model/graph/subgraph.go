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

// Package graph contains groups graph definitions and operations.
package graph

import (
	"go.chromium.org/luci/auth/identity"
)

type EdgeTag string

const (
	OWNS EdgeTag = "OWNS"
	IN   EdgeTag = "IN"
)

/*
Subgraph is directed multigraph with labeled edges and a designated root node.
Nodes are assigned integer IDs and edges are stored as a map
{node_from_id => label => node_to_id}. It simplifies serializing such graphs.
Nodes must be comparable and hashable, since we use them as a dictionary keys.
*/
type Subgraph struct {
	Nodes     []*SubgraphNode
	nodesToId map[string]int
	Edges     map[int]map[EdgeTag][]int
}

type SubgraphNode struct {
	Edges map[EdgeTag][]int
	identity.Kind
	Value string
}

// addNode adds the given node if not present.
func (s *Subgraph) addNode(graph *Graph, groupName string) (int, bool) {

	// If Node is already present.
	if _, ok := s.nodesToId[groupName]; ok {
		return s.nodesToId[groupName], false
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
	s.nodesToId[groupName] = len(s.Nodes) - 1

	s.Edges[s.nodesToId[groupName]] = map[EdgeTag][]int{}

	return s.nodesToId[groupName], true
}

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

	s.Nodes[from].Edges[relation] = append(s.Nodes[from].Edges[relation], to)
	if s.Edges[from] == nil {
		s.Edges[from] = map[EdgeTag][]int{}
	}
	s.Edges[from][relation] = append(s.Edges[from][relation], to)

	return true
}

// GetRelevantSubgraph returns groups that include the principal and owned by principal.
// Returns it in a graph form where edges represent relations "subset of" and "owned by";
// returns a completely empty graph if principal is a nonexistent group.
func (g *Graph) GetRelevantSubgraph(principal string) *Subgraph {
	subgraph := &Subgraph{}

	// principal is not present... return empty graph
	if _, ok := g.groups[principal]; !ok {
		return subgraph
	}

	return subgraph
}
