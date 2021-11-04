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
	"math"

	"go.chromium.org/luci/auth_service/api/rpcpb"
	"go.chromium.org/luci/common/errors"
)

// Graph is a static group graph.
type Graph struct {
	Nodes       []Node               // all graph nodes
	NodesByName map[string]NodeIndex // name => index in nodes
}

// NodeIndex is an index of a node within graph's list of nodes.
type NodeIndex uint16

// Node is a node in the group graph.
type Node struct {
	*AuthGroup             // The AuthGroup for this node.
	Nested     []NodeIndex // The nested groups by index.
	Parents    []NodeIndex // The parent groups by index.
	Index      NodeIndex   // This Node's index.
}

// Build constructs the graph from a list of model.AuthGroup.
func Build(groups []*AuthGroup) (*Graph, error) {
	if len(groups) > math.MaxUint16-1 {
		return nil, errors.Reason("too many groups (%d > %d)", len(groups), math.MaxUint16-1).Err()
	}

	// Build all nodes, but don't connect them yet.
	graph := &Graph{
		Nodes:       make([]Node, len(groups)),
		NodesByName: make(map[string]NodeIndex, len(groups)),
	}

	for idx, g := range groups {
		if _, ok := graph.NodesByName[g.ID]; ok {
			return nil, errors.Reason("bad model.AuthGroup, group %q is listed twice.", g.ID).Err()
		}
		graph.NodesByName[g.ID] = NodeIndex(idx)
		graph.Nodes[idx] = Node{
			AuthGroup: g,
			Index:     NodeIndex(idx),
			Nested:    make([]NodeIndex, 0, len(g.Nested)),
		}
	}

	// Connect Nodes by filling in Nested and Parents with indexes, now that we
	// have them all.
	for idx := range graph.Nodes {
		n := &graph.Nodes[idx]
		for _, nested := range n.AuthGroup.Nested {

			// Check if nested group even exists in graph.
			if nestedGr := graph.NodeByName(nested); nestedGr != nil {
				n.Nested = append(n.Nested, nestedGr.Index)
				nestedGr.Parents = append(nestedGr.Parents, n.Index)
			}
		}
	}

	return graph, nil
}

// NodeByName returns a node given its name or nil if not found.
func (g *Graph) NodeByName(name string) *Node {
	if idx, ok := g.NodesByName[name]; ok {
		return &g.Nodes[idx]
	}
	return nil
}

func (g *Graph) ToProto() *rpcpb.GroupGraph {
	graphProto := &rpcpb.GroupGraph{}
	graphProto.Nodes = make([]*rpcpb.Node, len(g.Nodes))
	for i, n := range g.Nodes {
		graphProto.Nodes[i] = &rpcpb.Node{}
		graphProto.Nodes[i] = n.ToProto()
	}

	return graphProto
}

func (n *Node) ToProto() *rpcpb.Node {
	return &rpcpb.Node{
		Group: n.AuthGroup.ToProto(),
		Nested: func() []uint32 {
			nestedNew := make([]uint32, len(n.Nested))
			for i, nIndex := range n.Nested {
				nestedNew[i] = uint32(nIndex)
			}
			return nestedNew
		}(),
		Parents: func() []uint32 {
			parentsNew := make([]uint32, len(n.Parents))
			for i, nIndex := range n.Parents {
				parentsNew[i] = uint32(nIndex)
			}
			return parentsNew
		}(),
		Index: uint32(n.Index),
	}
}
