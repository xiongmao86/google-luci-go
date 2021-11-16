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
	"go.chromium.org/luci/common/logging"
)

// Graph is a static group graph.
type Graph struct {
	Nodes       []Node               // all graph nodes
	NodesByName map[string]NodeIndex // Map name of node to index.
	AdjList     [][]NodeIndex        //
	Groups      []*AuthGroup
	Kind        identity.Kind // Is the principal a user?
}

// NodeIndex is an index of a node within graph's list of nodes.
type NodeIndex uint16

// Node is a node in the group graph.
type Node struct {
	Name  string
	Index NodeIndex
}

func InitializeGraph(ctx context.Context, principal string) (*Graph, error) {
	// I want this to initialize all the nodes with the correct association of
	// groupname and index
	groups, err := GetAllAuthGroups(ctx)
	if err != nil {

		// Put in correct error handling here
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
	// groups, err := GetAllAuthGroups(ctx)
	// if err != nil {
	// 	return nil, err
	// }

	// TODO(cjacomet): Check if the principal is a user or a group.
	//
	// Get groups that the user(principal) is directly included in.
	// This is currently assuming that our principal will be a user.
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

	// check if principal is user or group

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
		_, err := checkAuthGroup(ctx, visiting)
		if err != nil {

			queue = queue[1:]
		}

		// Create node
		// graph.addNode(visiting, NodeIndex(len(visited)-1))
		for _, neighbor := range g.Groups[g.NodesByName[visiting]].Nested {
			vIndex := g.NodesByName[visiting]

			// Check if node is even in there...
			// This is because in the test examples there would be nested gruops
			// that do not exist.
			_, err := checkAuthGroup(ctx, neighbor)
			// If no problem then let's add the edgie
			if err == nil {
				nIndex := g.NodesByName[neighbor]
				g.addEdge(vIndex, nIndex)
				queue = append(queue, neighbor)
			}
		}
		// Add neighbors to queue.
		// queue = append(queue, authGroup.Nested...)

		// dequeue
		queue = queue[1:]
	}

}

func checkAuthGroup(ctx context.Context, groupName string) (*AuthGroup, error) {
	// Add neighbors of the currently visiting Node
	// Probably fairly expensive operation to do a
	// datastore get for every node we visit can optimize later.
	authGroup, err := GetAuthGroup(ctx, groupName)

	// There was an issue getting the group from the datastore
	if err != nil {
		logging.Errorf(ctx, "group %v does not exist", groupName)
		return nil, err
	}
	return authGroup, nil
}

// addNode adds a Node to the Graph.
func (g *Graph) addNode(name string, index NodeIndex) {
	g.Nodes[index] = Node{
		Name:  name,
		Index: index,
	}
	g.NodesByName[name] = index
}

func (g *Graph) addEdge(from NodeIndex, to NodeIndex) {
	if len(g.AdjList[from]) > 0 {
		if contains(g.AdjList[from], to) {
			return
		}
	}
	g.AdjList[from] = append(g.AdjList[from], to)
}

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
