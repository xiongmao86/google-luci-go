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

import "sort"

type EdgeTag string

const (
	Owns EdgeTag = "OWNS"
	In   EdgeTag = "IN"
)

type NodeKind string

const (
	Identity NodeKind = "IDENTITY"
	Glob     NodeKind = "GLOB"
	Group    NodeKind = "GROUP"
)

// TODO(cjacomet): Add testing for JSON serialization output.

// Subgraph is directed multigraph with labeled edges and a designated root node.
// Nodes are assigned integer IDs and edges are stored as a map
// {node_from_id => label => node_to_id}.
type Subgraph struct {
	// All nodes in Subgraph.
	Nodes []*SubgraphNode `json:"nodes"`
	// Mapping of node to it's id within the list of all nodes.
	nodesToID map[string]int
	// All edges present in Subgraph.
	edges map[int]map[EdgeTag][]int
}

// SubgraphNode represents individual Nodes inside the Subgraph
type SubgraphNode struct {
	// Contains edge connections to this node.
	Edges map[EdgeTag][]int `json:"edges,omitempty"`
	// Type of Node, (user, group, bot, etc.).
	Kind NodeKind `json:"kind"`
	// Name of node, group-name usually.
	Value string `json:"value"`
}

// addNode adds the given node if not present.
//
// returns nodeID if present or if added.
func (s *Subgraph) addNode(kind NodeKind, value string) (int, bool) {
	// If Node is already present.
	if _, ok := s.nodesToID[value]; ok {
		return s.nodesToID[value], false
	}

	sNode := &SubgraphNode{
		Edges: map[EdgeTag][]int{},
		Kind:  kind,
		Value: value,
	}

	s.Nodes = append(s.Nodes, sNode)

	s.nodesToID[value] = len(s.Nodes) - 1

	s.edges[s.nodesToID[value]] = map[EdgeTag][]int{}

	return s.nodesToID[value], true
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

	if s.edges == nil {
		s.edges = map[int]map[EdgeTag][]int{}
	}

	// Specific node edges map.
	if s.Nodes[from].Edges == nil {
		s.Nodes[from].Edges = map[EdgeTag][]int{}
	}
	s.Nodes[from].Edges[relation] = sortedInsert(s.Nodes[from].Edges[relation], to)

	// All edges map.
	if s.edges[from] == nil {
		s.edges[from] = map[EdgeTag][]int{}
	}
	s.edges[from][relation] = sortedInsert(s.edges[from][relation], to)

	return true
}

// insertAt inserts an element (v) at the specified index (i)
// returns a new slice with the element inserted. A helper
// function to sortedInsert().
func insertAt(data []int, i int, v int) []int {
	if i == len(data) {
		return append(data, v)
	}

	data = append(data[:i+1], data[i:]...)

	data[i] = v

	return data
}

// sortedInsert inserts an element (v) into a slice in sorted
// order and returns a new slice with the element inserted.
// Does NOT allow duplicates. A helper function to addEdge().
// Taken from https://stackoverflow.com/questions/42746972/golang-insert-to-a-sorted-slice.
func sortedInsert(data []int, v int) []int {
	i := sort.Search(len(data), func(i int) bool { return data[i] >= v })
	if i < len(data) && data[i] == v {
		return data
	}
	return insertAt(data, i, v)
}
