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

	"go.chromium.org/luci/common/logging"
)

// Graph is a static group graph.
type Graph struct {
	Nodes []Node // all graph nodes
}

// NodeIndex is an index of a node within graph's list of nodes.
type NodeIndex uint16

// Node is a node in the group graph.
type Node struct {
	Name string
	ID   NodeIndex
}

// RetrieveSubgraph is used to fetch the subgraph that the principal
// is included in (directly and indirectly).
// See https://chrome-infra-auth.appspot.com/auth/lookup for the functionality in use.
//
// Returns a Graph on succesful completion with the nodes created that the principal
// was related to.
// Returns a datastore error if unsuccessful.
func RetrieveSubgraph(ctx context.Context, principal string) (*Graph, error) {
	groups, err := GetAllAuthGroups(ctx)
	if err != nil {
		return nil, err
	}

	// TODO(cjacomet): Check if the principal is a user or a group.
	//
	// Get groups that the user(principal) is directly included in.
	// This is currently assuming that our principal will be a user.
	memberMap := buildMemberMap(groups)
	directlyIncludedGroups := memberMap[principal]

	graph, err := traverse(ctx, directlyIncludedGroups)
	if err != nil {
		return nil, err
	}

	return graph, nil
}

// Traverse is a BFS starting from the Neighbors
// that the principal is directly included in. If the
// principal is a user then there will be groups that the
// user was found in, while if the principal is a group
// then the starting point will just be that group.
func traverse(ctx context.Context, din []string) (*Graph, error) {
	// Initialize variables that we'll use.
	visited := make(map[string]bool)
	queue := make([]string, 0)
	var visiting string
	graph := &Graph{}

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

		// Add neighbors of the currently visiting Node
		// Probably fairly expensive operation to do a
		// datastore get for every node we visit can optimize later.
		authGroup, err := GetAuthGroup(ctx, visiting)

		// There was an issue getting the group from the datastore
		if err != nil {
			logging.Warningf(ctx, "group %v does not exist", visiting)
			queue = queue[1:]
			continue
		}

		// Create node
		graph.addNode(visiting, NodeIndex(len(visited)-1))

		// Add neighbors to queue.
		queue = append(queue, authGroup.Nested...)

		// dequeue
		queue = queue[1:]
	}

	return graph, nil
}

// addNode adds a Node to the Graph.
func (g *Graph) addNode(name string, id NodeIndex) {
	g.Nodes = append(g.Nodes, Node{
		Name: name,
		ID:   id,
	})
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
