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
	"errors"
	"fmt"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/auth_service/impl/model"
)

// Graph represents a traversable group graph.
type Graph struct {
	// All graph nodes, key is group name.
	groups map[string]*groupNode
	// All known globs sorted alphabetically.
	// TODO(cjacomet): Sort globs alphabetically
	globs []identity.Glob
	// Group names that directly include the given identity.
	membersIndex map[identity.Identity][]string
	// Group names that directly include the given glob.
	globsIndex map[identity.Glob][]string
}

// groupNode contains information related to an individual group.
type groupNode struct {
	group *model.AuthGroup

	includes []*groupNode // groups directly included by this group.
	included []*groupNode // groups that directly include this group.
}

// initializeNodes initializes the groupNode(s) in the graph
// it creates a groupNode for every group in the datastore.
func (g *Graph) initializeNodes(groups []*model.AuthGroup) {
	for _, group := range groups {
		g.groups[group.ID] = &groupNode{group: group}
		// Populate globs.
		for _, glob := range group.Globs {
			identityGlob := identity.Glob(glob)
			if _, ok := g.globsIndex[identityGlob]; !ok {
				g.globs = append(g.globs, identityGlob)
			}
			g.globsIndex[identityGlob] = append(g.globsIndex[identityGlob], group.ID)
		}

		// Populate members.
		for _, member := range group.Members {
			memberIdentity := identity.Identity(member)
			g.membersIndex[memberIdentity] = append(g.membersIndex[memberIdentity], group.ID)
		}
	}

	// Populate includes and included.
	for _, parent := range groups {
		for _, nestedID := range parent.Nested {
			if nested, ok := g.groups[nestedID]; ok {
				g.groups[parent.ID].includes = append(g.groups[parent.ID].includes, nested)
				nested.included = append(nested.included, g.groups[parent.ID])
			}
		}
	}
}

////////////////////////////////////////////////////////////////////////////////////////

// NewGraph creates all groupNode(s) that are available in the graph.
func NewGraph(groups []*model.AuthGroup) (*Graph, error) {
	graph := &Graph{
		groups:       make(map[string]*groupNode, len(groups)),
		globs:        []identity.Glob{},
		membersIndex: map[identity.Identity][]string{},
		globsIndex:   map[identity.Glob][]string{},
	}

	graph.initializeNodes(groups)

	return graph, nil
}

// GetRelevantSubgraph returns a Subgraph of
// groups that include the principal and are owned by the principal.
//
// Subgraph is represented as series of nodes connected by labeled edges
// representing inclusion or ownership.
//
// Errors:
//	error adding node
//
func (g *Graph) GetRelevantSubgraph(principal NodeKey) (*Subgraph, error) {
	subgraph := &Subgraph{
		Nodes:     []*SubgraphNode{},
		nodesToID: map[NodeKey]int{},
	}

	var rootID int
	addedErr := errors.New(fmt.Sprintf("Error adding node with kind: %s value: %s.", principal.Kind, principal.Value))

	// Find the leaves of the graph. It's the only part that depends on the
	// exact kind of principal. Once we get to the leaf groups, everything is
	// uniform. After that, we just travel through the graph via traverse.
	switch principal.Kind {
	case Identity:
		rootID, added := subgraph.addNode(principal.Kind, principal.Value)
		if !added {
			return nil, addedErr
		}

		// Add globs that match identity and connect glob nodes to root.
		for glob, groupsThatHaveGlob := range g.globsIndex {
			principalIdentity := identity.Identity(principal.Value)

			// Find all globs that match the identity. The identity will
			// belong to all the groups that the glob belongs to.
			// TODO: make globsIndex an ordered map
			if glob.Match(principalIdentity) {
				globID, _ := subgraph.addNode(Glob, string(glob))
				subgraph.addEdge(rootID, In, globID)
				for _, group := range groupsThatHaveGlob {
					subgraph.addEdge(globID, In, g.traverse(group, subgraph))
				}
			}
		}

		// Find all the groups that directly mention the identity.
		for _, group := range g.membersIndex[identity.Identity(principal.Value)] {
			subgraph.addEdge(rootID, In, g.traverse(group, subgraph))
		}
	case Glob:
		rootID, added := subgraph.addNode(principal.Kind, principal.Value)
		if !added {
			return nil, addedErr
		}

		// Find all groups that directly mention the glob.
		for _, group := range g.globsIndex[identity.Glob(principal.Value)] {
			subgraph.addEdge(rootID, In, g.traverse(group, subgraph))
		}
	case Group:
		// Return an error if principal value is non existant in groups graph.
		if _, ok := g.groups[principal.Value]; !ok {
			return nil, errors.New(fmt.Sprintf("group: %s not found in groups graph.", principal.Value))
		}
		rootID = g.traverse(principal.Value, subgraph)
	default:
		return nil, errors.New("principal kind unknown")
	}

	subgraph.rootID = rootID

	return subgraph, nil
}

// traverse adds the given group and all groups that include it
// and owned by it (perhaps indirectly) to the subgraph s. Traverses
// the group graph g from leaves (most nested groups) to
// roots (least nested groups). Returns the id of the node added.
func (g *Graph) traverse(group string, s *Subgraph) int {
	groupID, added := s.addNode(Group, group)
	if added {
		groupN := g.groups[group]
		for _, supergroup := range groupN.included {
			s.addEdge(groupID, In, g.traverse(supergroup.group.ID, s))
		}
		for _, owned := range groupN.includes {
			s.addEdge(groupID, Owns, g.traverse(owned.group.ID, s))
		}
	}
	return groupID
}
