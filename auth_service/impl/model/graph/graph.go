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

// graph contains code related to groups graph.
package graph

import (
	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/auth_service/impl/model"
)

// Graph is used to run subgraph queries with a given principal
// (user/bot, group, glob). The Nodes represent all the nodes available
// in the graph(all groups + principal if principal is user/bot/glob).
// Whereas the AdjList provides the subgraph of the connections where
// the principal was found.
type Graph struct {
	// All graph nodes.
	nodes []groupNode
	// Group names that directly include the given identity.
	membersIndex map[identity.Identity][]string
	// Group names that directly include the given glob.
	globsIndex map[identity.Glob][]string
	// Group names that directly include the given group.
	groupsIndex map[string][]string
	// All known globs sorted alphabetically.
	globs []identity.Glob
}

// groupNode
type groupNode struct {
	group *model.AuthGroup

	includes []*groupNode // groups directly included by this group
	included []*groupNode // groups that directly include this group
}

// addNode adds a Node to the Graph.
//
// returns the Index where the node was placed at.
func (g *Graph) addNode(group *model.AuthGroup) {
	g.nodes = append(g.nodes, groupNode{
		group:    group,
		includes: []*groupNode{},
		included: []*groupNode{},
	})
}

// initializeNodes initializes the Nodes that are present/available in the graph
// it creates a Node for every group in the datastore and one additional Node if
// the principal is a user. It also initializes the mapping of Node name to index
// for g.NodesByName, so to find out what index a certain group is at g.NodesByName
// can be used to find the mapping.
func (g *Graph) initializeNodes(groups []*model.AuthGroup) {
	g.nodes = make([]groupNode, len(groups))
	for i, group := range groups {
		g.nodes[i] = groupNode{
			group:    group,
			includes: []*groupNode{},
			included: []*groupNode{},
		}
	}
}

////////////////////////////////////////////////////////////////////////////////////////

// NewGraph creates all nodes that are available in the graph.
// Does NOT connect any edges.
//
// Errors:
// 	datastore.ErrNoSuchEntity - returned if there is an issue fetching the auth groups
//  errors.New("invalid principal given") - if the principal supplied is invalid.
func NewGraph(groups []*model.AuthGroup) (*Graph, error) {
	graph := &Graph{}

	graph.initializeNodes(groups)

	return graph, nil
}
