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

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
)

// Graph is a static group graph.
type Graph struct {
	Nodes       []Node               // All graph nodes
	NodesByName map[string]NodeIndex // Map name of node to index.
	AdjList     [][]NodeIndex        // Adjlist for subgraph
	Groups      []*AuthGroup         // All AuthGroups present in datastore
	Kind        identity.Kind        // Kind of query being run, user/group
}

// NodeIndex is an index of a node within graph's list of nodes.
type NodeIndex uint16

// Node is a node in the group graph.
type Node struct {
	Name  string
	Index NodeIndex
}

// InitializeGraph creates all nodes that are available in the graph.
// Does NOT connect any edges, nodes are essentially just groups that
// are present in the datastore with the exception of one node that *may*
// be created for the user if the principal is a user. If the principal is a group
// then all nodes will be groups.
//
//
func InitializeGraph(ctx context.Context, principal string) (*Graph, error) {
	// I want this to initialize all the nodes with the correct association of
	// groupname and index
	groups, err := GetAllAuthGroups(ctx)
	if err != nil {
		return nil, nil
	}
	principalIdentity := identity.Identity(principal)

	graph := &Graph{
		Nodes:       make([]Node, len(groups)),
		NodesByName: make(map[string]NodeIndex, len(groups)),
		AdjList:     make([][]NodeIndex, len(groups)),
		Groups:      groups,
		Kind:        principalIdentity.Kind(),
	}
	for idx, group := range groups {
		graph.addNode(group.ID, NodeIndex(idx))
	}
	if graph.Kind == identity.User {
		logging.Infof(ctx, "user %v", graph.Kind)
		index := NodeIndex(len(graph.Nodes))
		graph.Nodes = append(graph.Nodes, Node{})
		graph.addNode(principal, index)
		graph.AdjList = append(graph.AdjList, make([]NodeIndex, 0))
	}
	return graph, nil
}

// RetrieveSubgraph is used to fetch the subgraph that the principal
// is included in (directly and indirectly).
// See https://chrome-infra-auth.appspot.com/auth/lookup for the functionality in use.
//
// Returns a Graph on succesful completion with the nodes created that the principal
// was related to.
// Returns a datastore error if unsuccessful.
func RetrieveSubgraph(ctx context.Context, principal string) (*Graph, error) {
	graph, _ := InitializeGraph(ctx, principal)
	var directlyIncludedGroups []string

	if graph.Kind == identity.User {
		memberMap := buildMemberMap(graph.Groups)
		directlyIncludedGroups = memberMap[principal]
		for _, neighbor := range directlyIncludedGroups {
			graph.addEdge(graph.NodesByName[principal], graph.NodesByName[neighbor])
		}
	} else {
		directlyIncludedGroups = append(make([]string, 0), principal)
	}

	graph.traverse(ctx, directlyIncludedGroups)

	return graph, nil
}

// Traverse is a BFS starting from the Neighbors
// that the principal is directly included in. If the
// principal is a user then there will be groups that the
// user was found in, while if the principal is a group
// then the starting point will just be that group.
func (g *Graph) traverse(ctx context.Context, din []string) {
	// Initialize variables that we'll use.
	visited := make(map[string]bool)
	queue := make([]string, 0)
	var visiting string

	// Append immediate neighbors
	queue = append(queue, din...)

	// Basic BFS
	for len(queue) != 0 {
		// Currently looking at...
		visiting = queue[0]

		// Skip if we've already visited
		if visited[visiting] {
			logging.Infof(ctx, "skipping group: %v", visiting)
			queue = queue[1:]
			continue
		}

		// Mark as visited
		visited[visiting] = true
		_, err := g.checkAuthGroup(visiting)
		if err != nil {

			queue = queue[1:]
		}

		// Check neighbors
		for _, neighbor := range g.Groups[g.NodesByName[visiting]].Nested {
			vIndex := g.NodesByName[visiting]

			// Check if node is even in there...
			// This is because in the test examples there would be nested gruops
			// that do not exist.
			_, err := g.checkAuthGroup(neighbor)
			// If no problem then let's add the edgie
			if err == nil {
				nIndex := g.NodesByName[neighbor]
				g.addEdge(vIndex, nIndex)
				queue = append(queue, neighbor)
			}
		}
		// dequeue
		queue = queue[1:]
	}
}

// checkAuthGroup
func (g *Graph) checkAuthGroup(groupName string) (*AuthGroup, error) {
	if _, ok := g.NodesByName[groupName]; !ok {
		return nil, errors.Annotate(datastore.ErrNoSuchEntity, "group %v not found", groupName).Err()
	}

	return g.Groups[g.NodesByName[groupName]], nil
}

// addNode adds a Node to the Graph.
func (g *Graph) addNode(name string, index NodeIndex) {
	g.Nodes[index] = Node{
		Name:  name,
		Index: index,
	}
	g.NodesByName[name] = index
}

// addEdge adds an edge from (NodeIndex) to(NodeIndex)
// if the edge is already present in the Adjacency List
// the function doesn't do anything to the Adjacency List.
func (g *Graph) addEdge(from NodeIndex, to NodeIndex) {
	if len(g.AdjList[from]) > 0 {
		if contains(g.AdjList[from], to) {
			return
		}
	}
	g.AdjList[from] = append(g.AdjList[from], to)
}

// contains checks if the corresponding target node is present
// in the NodeIndex slice given. Helper function for addEdge.
func contains(src []NodeIndex, target NodeIndex) bool {
	for _, curr := range src {
		if curr == target {
			return true
		}
	}
	return false
}

// buildMemberMap builds the map of what groups a member belongs to
// where map k => member name, v => []string of groups member was found in.
// This is used to determine what groups a user is directly included in.
func buildMemberMap(groups []*AuthGroup) map[string][]string {
	memberMap := make(map[string][]string)
	for _, group := range groups {
		for _, mem := range group.Members {
			memberMap[mem] = append(memberMap[mem], group.ID)
		}
	}
	return memberMap
}
