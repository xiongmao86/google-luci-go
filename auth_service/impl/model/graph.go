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

// Graph is used to run subgraph queries with a given principal
// (user/bot, group, glob). The Nodes represent all the nodes available
// in the graph(all groups + principal if principal is user/bot/glob).
// Whereas the AdjList provides the subgraph of the connections where
// the principal was found.
type Graph struct {
	Nodes         []Node               // All graph nodes
	NodesByName   map[string]NodeIndex // Map name of node to index.
	NestedIndexes map[string][]string  // map what nodes this current node is nested in
	AdjList       [][]NodeIndex        // Adjlist for subgraph
	Groups        []*AuthGroup         // All AuthGroups present in datastore
	Query                              // Kind of Query being run, includes principal and identity.Kind
	Root          Node                 // The root node for our subgraph
}

// NodeIndex is an index of a node within graph's list of nodes.
type NodeIndex uint16

// Node is a node in the group graph.
type Node struct {
	Name  string    // Name of this node, e.g: "test-group-1", "user:test@example.com"
	Index NodeIndex // Index where this node is placed in the Graph
}

// Query includes what the user had requested to lookup as well as
// what kind of query it is.
type Query struct {
	Principal string
	Kind      identity.Kind // Kind of query being run, user/group
}

// addNode adds a Node to the Graph.
//
// returns the Index where the node was placed at.
func (g *Graph) addNode(name string) NodeIndex {
	// TODO(cjacomet): Optimize to not append but instead reuse indexes
	// if a node was removed.
	index := NodeIndex(len(g.Nodes))
	g.Nodes = append(g.Nodes, Node{
		Name:  name,
		Index: index,
	})
	g.NodesByName[name] = index
	return index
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

// initializeNodes initializes the Nodes that are present/available in the graph
// it creates a Node for every group in the datastore and one additional Node if
// the principal is a user. It also initializes the mapping of Node name to index
// for g.NodesByName, so to find out what index a certain group is at g.NodesByName
// can be used to find the mapping.
func (g *Graph) initializeNodes() {
	g.Nodes = make([]Node, 0)
	g.NodesByName = make(map[string]NodeIndex)
	for _, group := range g.Groups {
		g.addNode(group.ID)
	}
	if g.Query.Kind == identity.User {
		index := g.addNode(g.Query.Principal)
		g.Root = g.Nodes[index]
	} else {
		g.Root = g.Nodes[g.NodesByName[g.Query.Principal]]
	}
}

// initializeNestedIndexes initializes a map in the graph.
// The map is for identifying what groups include a certain node
// as a subgroup of a given group.
// E.g. group A has subgroups [B,C,D]
// 		group B has subgroups [C,D]
// The map would then allow us to look at what groups
// have C as a sub group. So if we looked at g.NestedIndexes["C"]
// we'd get ["A", "B"].
func (g *Graph) initializeNestedIndexes() {
	g.NestedIndexes = make(map[string][]string)
	for _, group := range g.Groups {
		for _, nested := range group.Nested {
			g.NestedIndexes[nested] = append(g.NestedIndexes[nested], group.ID)
		}
	}
}

// checkAuthGroup checks that an authGroup is present. Uses the g.NodesByName map
// to check if the group was present when all the groups were pulled from the datastore
// initially.
//
// returns an error, datastore.ErrNoSuchEntity if the group was not found in the map.
func (g *Graph) checkAuthGroup(groupName string) (*AuthGroup, error) {
	if _, ok := g.NodesByName[groupName]; !ok {
		return nil, errors.Annotate(datastore.ErrNoSuchEntity, "group %v not found", groupName).Err()
	}
	return g.Groups[g.NodesByName[groupName]], nil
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

	// Append immediate neighbors (directly included neighbors)
	queue = append(queue, din...)

	// Basic BFS
	for len(queue) != 0 {
		// Currently looking at...
		visiting = queue[0]

		// Skip if we've already visited
		if visited[visiting] {
			logging.Infof(ctx, "group has already been visited: %v", visiting)
			queue = queue[1:]
			continue
		}

		// Mark as visited
		visited[visiting] = true

		// Group that got added to queue is not present in datastore.
		_, err := g.checkAuthGroup(visiting)
		if err != nil {
			logging.Infof(ctx, "group %v is not present in datastore.", visiting)
			queue = queue[1:]
			continue
		}

		// Check neighbors
		for _, neighbor := range g.NestedIndexes[visiting] {
			vIndex := g.NodesByName[visiting]
			_, err := g.checkAuthGroup(neighbor)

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

////////////////////////////////////////////////////////////////////////////////////////

// InitializeGraph creates all nodes that are available in the graph.
// Does NOT connect any edges, nodes are essentially just groups that
// are present in the datastore with the exception of one node that *may*
// be created for the user if the principal is a user. If the principal is a group
// then all nodes will be groups.
//
// Errors:
// 	datastore.ErrNoSuchEntity - returned if there is an issue fetching the auth groups
//  errors.New("invalid principal given") - if the principal supplied is invalid.
func InitializeGraph(ctx context.Context, principal string) (*Graph, error) {
	groups, err := GetAllAuthGroups(ctx)
	if err != nil {
		logging.Errorf(ctx, "unable to fetch groups from datastore %q.", err)
		return nil, err
	}

	// TODO(cjacomet): Replace with better error type specifically for graph.
	if principal == "" {
		logging.Errorf(ctx, "invalid principal given (empty or nil).")
		return nil, errors.New("invalid principal given.")
	}

	query := Query{
		Principal: principal,
		Kind:      identity.Identity(principal).Kind(),
	}

	graph := &Graph{
		Groups: groups,
		Query:  query,
	}

	graph.initializeNodes()
	graph.initializeNestedIndexes()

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
	graph, err := InitializeGraph(ctx, principal)
	if err != nil {
		return nil, errors.Annotate(err, "Graph Initialization failed.").Err()
	}
	graph.AdjList = make([][]NodeIndex, len(graph.Nodes))

	// startingGroups
	var startingGroups []string

	if graph.Kind == identity.User {
		memberMap := buildMemberMap(graph.Groups)
		startingGroups = memberMap[principal]
		for _, neighbor := range startingGroups {
			graph.addEdge(graph.NodesByName[principal], graph.NodesByName[neighbor])
		}
	} else {
		startingGroups = []string{principal}
	}

	graph.traverse(ctx, startingGroups)

	return graph, nil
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
