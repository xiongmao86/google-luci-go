// Copyright 2025 The LUCI Authors.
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

import { Box } from '@mui/material';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { Panel, PanelGroup, PanelResizeHandle } from 'react-resizable-panels';
import { useDebounce } from 'react-use';
import {
  ReactFlow,
  Background,
  Controls,
  MiniMap,
  useNodesState,
  useEdgesState,
  ReactFlowProvider,
  useReactFlow,
  Panel as ReactFlowPanel,
  Node,
  Edge,
} from 'reactflow';
import 'reactflow/dist/style.css';

import { useDeclareTabId } from '@/generic_libs/components/routed_tabs/context';

import { FakeGraphGenerator } from '../fake_turboci_graph';
import { TurboCIGraphBuilder } from '../utils/graph_builder';

import { CollapsibleNode } from './collapsible_node';
import { InspectorPanel } from './inspector_panel/inspector_panel';

// Fake TurboCI data. To be replaced once TurboCI APIs are available.
const graphGenerator = new FakeGraphGenerator({
  workPlanIdStr: 'test-plan',
  numBuilds: 30,
  avgTestsPerBuild: 3,
  numSourceChanges: 3,
});
const turboCiGraph = graphGenerator.generate();

// We must explicit set all top/right/bottom/left border properties here instead
// of just setting "border" because React does not work well when mixing shorthand
// and non-shorthand CSS properties.
const matchingNodeStyle = {
  borderTop: '2px solid #007bff',
  borderRight: '2px solid #007bff',
  borderBottom: '2px solid #007bff',
  borderLeft: '2px solid #007bff',
  boxShadow: '0 0 10px #007bff',
};

function Graph() {
  const [nodes, setNodes, onNodesChange] = useNodesState([]);
  const [edges, setEdges, onEdgesChange] = useEdgesState([]);
  const { fitView } = useReactFlow();
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedNodeId, setSelectedNodeId] = useState<string | undefined>(
    undefined,
  );
  const [collapsedNodeIds, setCollapsedNodeIds] = useState<Set<string>>(
    new Set(),
  );

  // Register custom node types
  const nodeTypes = useMemo(() => ({ collapsibleNode: CollapsibleNode }), []);

  // Perform initial graph build and one-time topological analysis.
  // We calculate adjacency and in-degrees once here to avoid re-calculating them
  // on every collapse toggle.
  const graphTopology = useMemo(() => {
    // Convert TurboCI Graph to list of nodes and edges that React Flow understands.
    const { nodes, edges } = new TurboCIGraphBuilder(turboCiGraph).build();

    const adj = new Map<string, string[]>();
    const inDegree = new Map<string, number>();

    edges.forEach((e) => {
      if (!adj.has(e.source)) adj.set(e.source, []);
      adj.get(e.source)!.push(e.target);
      inDegree.set(e.target, (inDegree.get(e.target) || 0) + 1);
    });

    // Identify which nodes are allowed to be collapsible parents.
    // A parent fulfills this if it has at least one child with strictly 1 parent (itself).
    const collapsibleParents = new Set<string>();
    edges.forEach((e) => {
      if (inDegree.get(e.target) === 1) {
        collapsibleParents.add(e.source);
      }
    });

    return {
      layoutedNodes: nodes,
      layoutedEdges: edges,
      adj,
      inDegree,
      collapsibleParents,
    };
  }, []);

  const { hiddenNodes, hiddenEdges } = useMemo(() => {
    return getHiddenElements(
      collapsedNodeIds,
      graphTopology.layoutedEdges,
      graphTopology.adj,
      graphTopology.inDegree,
    );
  }, [collapsedNodeIds, graphTopology]);

  const renderedNodes = useMemo(() => {
    return graphTopology.layoutedNodes.map((node) => {
      const canCollapse = graphTopology.collapsibleParents.has(node.id);
      return {
        ...node,
        type: canCollapse ? 'collapsibleNode' : undefined,
        hidden: hiddenNodes.has(node.id),
        data: {
          ...node.data,
          isCollapsed: collapsedNodeIds.has(node.id),
          canCollapse,
          onToggleCollapse: (id: string) => {
            setCollapsedNodeIds((prev) => {
              const next = new Set(prev);
              if (next.has(id)) {
                next.delete(id);
              } else {
                next.add(id);
              }
              return next;
            });
          },
        },
      };
    });
  }, [graphTopology, hiddenNodes, collapsedNodeIds, setCollapsedNodeIds]);

  const renderedEdges = useMemo(() => {
    return graphTopology.layoutedEdges.map((edge) => ({
      ...edge,
      hidden: hiddenEdges.has(edge.id),
    }));
  }, [graphTopology.layoutedEdges, hiddenEdges]);

  useEffect(() => {
    setNodes(renderedNodes);
    setEdges(renderedEdges);
  }, [renderedNodes, renderedEdges, setNodes, setEdges]);

  useDebounce(
    () => {
      const matchedNodeIds: string[] = [];
      const searchFilteredNodes = renderedNodes.map((node) => {
        const nodeMatch =
          searchQuery &&
          !node.hidden &&
          node.data.label
            ?.toLocaleLowerCase()
            .includes(searchQuery.toLocaleLowerCase());

        if (nodeMatch) {
          matchedNodeIds.push(node.id);
          return {
            ...node,
            style: {
              ...node.style,
              ...matchingNodeStyle,
            },
          };
        } else {
          return node;
        }
      });

      if (matchedNodeIds.length > 0) {
        fitView({
          nodes: matchedNodeIds.map((id) => ({ id })),
          duration: 500,
        });
      }

      setNodes(searchFilteredNodes);
    },
    300,
    [searchQuery, renderedNodes, fitView, setNodes],
  );

  // Use useCallback even with no dependencies to prevent React creating a new
  // function reference on every render.
  // https://reactflow.dev/learn/advanced-use/performance#memoize-functions
  const onNodeClick = useCallback((_: React.MouseEvent, node: Node) => {
    setSelectedNodeId(node.id);
  }, []);

  const onInspectorClose = useCallback(() => {
    setSelectedNodeId(undefined);
  }, []);

  const selectedNode = useMemo(() => {
    return nodes.find((n) => n.id === selectedNodeId);
  }, [nodes, selectedNodeId]);

  return (
    <PanelGroup
      direction="horizontal"
      style={{ height: '100%', width: '100%' }}
    >
      <Panel minSize={50}>
        <ReactFlow
          nodes={nodes}
          edges={edges}
          nodeTypes={nodeTypes}
          onNodesChange={onNodesChange}
          onEdgesChange={onEdgesChange}
          onNodeClick={onNodeClick}
          fitView
        >
          <Background />
          <Controls />
          <MiniMap />
          <ReactFlowPanel position="top-left">
            <input
              type="text"
              placeholder="Search nodes..."
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              style={{ padding: '8px', width: '200px' }}
            />
          </ReactFlowPanel>
        </ReactFlow>
      </Panel>
      {selectedNodeId && (
        <>
          <PanelResizeHandle>
            <Box
              sx={{
                width: '8px',
                height: '100%',
                cursor: 'col-resize',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                bgcolor: 'action.hover',
                '&:hover': { bgcolor: 'action.selected' },
              }}
            >
              <Box sx={{ width: '2px', height: '24px', bgcolor: 'divider' }} />
            </Box>
          </PanelResizeHandle>
          <Panel defaultSize={30} minSize={20}>
            <InspectorPanel
              nodeId={selectedNodeId}
              viewData={selectedNode?.data?.view}
              onClose={onInspectorClose}
            />
          </Panel>
        </>
      )}
    </PanelGroup>
  );
}

// ReactFlowProvider must wrap the child component in order for the child component
// to utilize React Flow hooks.
function GraphView() {
  useDeclareTabId('graph');

  return (
    <div style={{ height: '80vh' }}>
      <ReactFlowProvider>
        <Graph />
      </ReactFlowProvider>
    </div>
  );
}

export { GraphView as Component };

/**
 * Traverses the graph to identify nodes and edges that should be hidden based
 * on the set of currently collapsed parent nodes.
 */
function getHiddenElements(
  collapsedNodeIds: Set<string>,
  allEdges: Edge[],
  adj: Map<string, string[]>,
  inDegree: Map<string, number>,
): { hiddenNodes: Set<string>; hiddenEdges: Set<string> } {
  const hiddenNodes = new Set<string>();
  const hiddenEdges = new Set<string>();

  if (collapsedNodeIds.size === 0) {
    return { hiddenNodes, hiddenEdges };
  }

  const queue = Array.from(collapsedNodeIds);
  const visited = new Set<string>(queue);

  while (queue.length > 0) {
    const parentId = queue.shift()!;
    const children = adj.get(parentId);

    if (children) {
      children.forEach((childId) => {
        // Only hide a child if it strictly belongs ONLY to the current parent chain.
        if ((inDegree.get(childId) || 0) === 1) {
          if (!hiddenNodes.has(childId)) {
            hiddenNodes.add(childId);
            if (!visited.has(childId)) {
              visited.add(childId);
              queue.push(childId);
            }
          }
        }
      });
    }
  }

  // Hide edges that connect to at least one hidden node
  allEdges.forEach((e) => {
    if (hiddenNodes.has(e.source) || hiddenNodes.has(e.target)) {
      hiddenEdges.add(e.id);
    }
  });

  return { hiddenNodes, hiddenEdges };
}
