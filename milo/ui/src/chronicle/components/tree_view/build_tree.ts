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

import {
  KeyboardEvent,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';

import { CheckView } from '@/proto/turboci/graph/orchestrator/v1/check_view.pb';
import { StageView } from '@/proto/turboci/graph/orchestrator/v1/stage_view.pb';

// --- Mocks & Setup ---

// --- Types & Helpers for Graph Processing ---
export type NodeStatus =
  | 'COMPLETE'
  | 'RUNNING'
  | 'WAITING'
  | 'PLANNED'
  | 'UNKNOWN';
export type NodeType = 'CHECK' | 'STAGE';

export interface GraphNode {
  id: string;
  type: NodeType;
  label: string;
  status: NodeStatus;
  children: Set<string>;
  parents: Set<string>;
  raw?: CheckView | StageView;
}

export interface Graph {
  nodes: Record<string, GraphNode>;
  roots: string[];
}

const mapStateToStatus = (state: number | undefined): NodeStatus => {
  if (state === undefined) return 'UNKNOWN';
  switch (state) {
    case 40:
      return 'COMPLETE';
    case 20:
      return 'RUNNING';
    case 30:
      return 'WAITING';
    case 10:
      return 'PLANNED';
    default:
      return 'UNKNOWN';
  }
};

export function BuildVisualGraph(
  stages: StageView[],
  checks: CheckView[],
): Graph {
  const nodes: Record<string, GraphNode> = {};
  const allNodeIds = new Set<string>();
  const nonRootNodes = new Set<string>();

  const getNode = (
    id: string,
    type: NodeType,
    defaultStatus: NodeStatus = 'PLANNED',
  ): GraphNode => {
    if (nodes[id]) return nodes[id];
    nodes[id] = {
      id,
      type,
      label: id,
      status: defaultStatus,
      children: new Set(),
      parents: new Set(),
    };
    allNodeIds.add(id);
    return nodes[id];
  };

  checks.forEach((cv) => {
    const checkId = cv.check?.identifier?.id;
    if (!checkId) return;
    const checkNode = getNode(
      checkId,
      'CHECK',
      mapStateToStatus(cv.check?.state),
    );
    checkNode.raw = cv;
  });

  stages.forEach((sv) => {
    const stageId = sv.stage?.identifier?.id;
    if (!stageId) return;
    const stageNode = getNode(stageId, 'STAGE');
    stageNode.status = mapStateToStatus(sv.stage?.state);
    stageNode.raw = sv;

    sv.stage?.assignments?.forEach((assignment) => {
      const checkId = assignment.target?.id;
      if (checkId) {
        const checkNode = getNode(checkId, 'CHECK', 'UNKNOWN');
        checkNode.children.add(stageId);
        getNode(stageId, 'STAGE').parents.add(checkId);
        nonRootNodes.add(stageId);
      }
    });

    const assignedCheckId = sv.stage?.assignments?.[0]?.target?.id;
    if (assignedCheckId) {
      sv.stage?.dependencies?.edges?.forEach((edge) => {
        const dependencyCheckId = edge.target?.check?.id;
        if (dependencyCheckId && dependencyCheckId !== assignedCheckId) {
          getNode(dependencyCheckId, 'CHECK', 'COMPLETE');
          getNode(dependencyCheckId, 'CHECK').children.add(assignedCheckId);
          getNode(assignedCheckId, 'CHECK').parents.add(dependencyCheckId);
          nonRootNodes.add(assignedCheckId);
        }
      });
    }
  });

  const roots = Array.from(allNodeIds).filter((id) => !nonRootNodes.has(id));
  roots.sort();
  return { nodes, roots };
}

// Calculates the total number of unique nodes in a subtree
export function SubtreeSize(graph: Graph, startNodeId: string): number {
  const visited = new Set<string>();
  const stack = [startNodeId];
  while (stack.length > 0) {
    const nodeId = stack.pop()!;
    if (!visited.has(nodeId)) {
      visited.add(nodeId);
      const node = graph.nodes[nodeId];
      if (node) {
        node.children.forEach((childId) => stack.push(childId));
      }
    }
  }
  return visited.size;
}

// --- Abstract Tree Navigation Module ---

export interface FlatTreeItem {
  id: string; // The graph node ID
  key: string; // Unique rendering key for this specific row appearance
  depth: number;
  isRepeated: boolean;
  isCycle: boolean;
  hasChildren: boolean;
  parentId: string | null;
  isMatch: boolean; // True if this node directly matched the current filter
}

export interface UseTreeNavigationProps {
  graph: Graph;
  defaultExpandedDepth?: number;
}

export function UseTreeNavigation({
  graph,
  defaultExpandedDepth = 2,
}: UseTreeNavigationProps) {
  const [expandedIds, setExpandedIds] = useState<Set<string>>(new Set());
  const [selectedKey, setSelectedKey] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');

  const initializedRef = useRef(false);
  if (!initializedRef.current && graph.roots.length > 0) {
    initializedRef.current = true;
    const initialExpanded = new Set<string>();
    const stack = graph.roots.map((r) => ({ id: r, depth: 0 }));
    while (stack.length) {
      const { id, depth } = stack.pop()!;
      if (depth < defaultExpandedDepth) {
        initialExpanded.add(id);
        graph.nodes[id]?.children.forEach((c) =>
          stack.push({ id: c, depth: depth + 1 }),
        );
      }
    }
    setExpandedIds(initialExpanded);
  }

  // --- Filtering Logic ---

  // Lazy cache for full-text search strings of nodes.
  // Only populated when a search is first initiated.
  const searchIndexRef = useRef<Record<string, string> | null>(null);

  // Reset search index if the graph data itself changes entirely
  useEffect(() => {
    searchIndexRef.current = null;
  }, [graph]);

  // 1. Find all nodes that directly match the query (searching raw JSON data)
  const directMatches = useMemo(() => {
    if (!searchQuery.trim()) return null;
    const query = searchQuery.toLowerCase();

    // Lazily build the index on first search
    if (!searchIndexRef.current) {
      searchIndexRef.current = {};
      const nodes = Object.values(graph.nodes);
      for (let i = 0; i < nodes.length; i++) {
        const node = nodes[i];
        // Create a searchable string containing label and full raw JSON data
        searchIndexRef.current[node.id] = (
          node.label +
          ' ' +
          (node.raw ? JSON.stringify(node.raw) : '')
        ).toLowerCase();
      }
    }

    const index = searchIndexRef.current;
    const matches = new Set<string>();
    for (const id in index) {
      if (index[id].includes(query)) {
        matches.add(id);
      }
    }
    return matches;
  }, [graph, searchQuery]);

  // 2. Expand matches to include necessary context (ancestors) and results (subtree)
  const filteredNodeSet = useMemo(() => {
    if (!directMatches) return null;
    if (directMatches.size === 0) return new Set<string>();

    // Find ancestors (to show context up to roots)
    const ancestors = new Set<string>();
    const stack = Array.from(directMatches);
    while (stack.length) {
      const id = stack.pop()!;
      graph.nodes[id]?.parents.forEach((p) => {
        if (!ancestors.has(p)) {
          ancestors.add(p);
          stack.push(p);
        }
      });
    }

    // Find descendants (to show subtrees of matches)
    // cast to string[] specifically because directMatches is a Set<string>
    const descendants = transitiveDescendents(
      graph,
      Array.from(directMatches) as string[],
    );

    return new Set([...directMatches, ...ancestors, ...descendants]);
  }, [graph, directMatches]);

  // Auto-expand relevant nodes when searching
  useEffect(() => {
    if (directMatches && directMatches.size > 0) {
      // Expand matches and all their ancestors so they are visible
      const toExpand = new Set<string>(directMatches);
      const stack = Array.from(directMatches);
      while (stack.length) {
        const id = stack.pop()!;
        graph.nodes[id]?.parents.forEach((p) => {
          if (!toExpand.has(p)) {
            toExpand.add(p);
            stack.push(p);
          }
        });
      }
      setExpandedIds(toExpand);
    }
  }, [graph, directMatches]);

  // Linearize the graph for rendering / navigation
  const visibleItems = useMemo(() => {
    const items: FlatTreeItem[] = [];
    const globallyVisited = new Set<string>();

    const traverse = (
      nodeId: string,
      depth: number,
      path: Set<string>,
      parentId: string | null,
    ) => {
      // Filter check: skip if a filter is active and node is not in allowed set
      if (filteredNodeSet && !filteredNodeSet.has(nodeId)) return;

      const node = graph.nodes[nodeId];
      if (!node) return;

      const isCycle = path.has(nodeId);
      const isRepeated = globallyVisited.has(nodeId);
      globallyVisited.add(nodeId);

      const children = Array.from(node.children || []).sort();
      const hasChildren = children.length > 0;
      const isMatch = directMatches ? directMatches.has(nodeId) : false;

      const key = `${parentId || 'root'}-${nodeId}-${items.length}`;

      items.push({
        id: nodeId,
        key,
        depth,
        isRepeated,
        isCycle,
        hasChildren,
        parentId,
        isMatch,
      });

      if (
        !isCycle &&
        (!isRepeated || expandedIds.has(nodeId)) &&
        expandedIds.has(nodeId)
      ) {
        const newPath = new Set(path).add(nodeId);
        for (const childId of children) {
          traverse(childId, depth + 1, newPath, nodeId);
        }
      }
    };

    graph.roots.forEach((rootId) => traverse(rootId, 0, new Set(), null));
    return items;
  }, [graph, expandedIds, filteredNodeSet, directMatches]);

  // Ensure initial selection matches something visible
  useEffect(() => {
    // If selection is lost (e.g. due to filter), select the first visible item
    if (
      visibleItems.length > 0 &&
      (!selectedKey || !visibleItems.some((i) => i.key === selectedKey))
    ) {
      setSelectedKey(visibleItems[0].key);
    }
  }, [visibleItems, selectedKey]);

  // --- Navigation Logic ---

  const scrollSelectedIntoView = useCallback((index: number) => {
    const element = document.getElementById(`tree-row-${index}`);
    if (element) {
      element.scrollIntoView({ block: 'nearest' });
    }
  }, []);

  const handleKeyDown = useCallback(
    (e: KeyboardEvent) => {
      if (e.ctrlKey || e.altKey || e.metaKey) return;

      const currentIndex = visibleItems.findIndex(
        (item) => item.key === selectedKey,
      );
      if (currentIndex === -1 && visibleItems.length > 0) {
        setSelectedKey(visibleItems[0].key);
        return;
      }

      let newIndex = currentIndex;
      const currentItem = visibleItems[currentIndex];

      const updateRecursiveState = (
        startId: string,
        shouldExpand: boolean,
        baseSet: Set<string>,
      ): Set<string> => {
        const descendants = transitiveDescendents(graph, startId);
        const nextSet = new Set(baseSet);
        if (shouldExpand) {
          nextSet.add(startId);
          descendants.forEach((id) => nextSet.add(id));
        } else {
          nextSet.delete(startId);
          descendants.forEach((id) => nextSet.delete(id));
        }
        return nextSet;
      };

      switch (e.key) {
        // Go down (shift+j on current level)
        case 'j':
        case 'J':
        case 'ArrowDown':
          e.preventDefault();
          if (e.shiftKey || e.key === 'J') {
            for (let i = currentIndex + 1; i < visibleItems.length; i++) {
              if (visibleItems[i].depth < currentItem.depth) break;
              if (visibleItems[i].depth === currentItem.depth) {
                newIndex = i;
                break;
              }
            }
          } else {
            newIndex = Math.min(visibleItems.length - 1, currentIndex + 1);
          }
          break;

        // Go up (shift+k on current level)
        case 'k':
        case 'K':
        case 'ArrowUp':
          e.preventDefault();
          if (e.shiftKey || e.key === 'K') {
            for (let i = currentIndex - 1; i >= 0; i--) {
              if (visibleItems[i].depth < currentItem.depth) break;
              if (visibleItems[i].depth === currentItem.depth) {
                newIndex = i;
                break;
              }
            }
          } else {
            newIndex = Math.max(0, currentIndex - 1);
          }
          break;

        // Toggle collapse all
        case 'O':
          e.preventDefault();
          if (currentItem) {
            const isCurrentlyExpanded = expandedIds.has(currentItem.id);
            setExpandedIds((prev) =>
              updateRecursiveState(currentItem.id, !isCurrentlyExpanded, prev),
            );
          }
          return;

        // Toggle collapse
        case 'o':
        case 'Enter':
        case ' ': {
          e.preventDefault();
          if (currentItem) {
            setExpandedIds((prev) => {
              const next = new Set(prev);
              if (next.has(currentItem.id)) next.delete(currentItem.id);
              else next.add(currentItem.id);
              return next;
            });
          }
          return;
        }

        // Go up and collapse
        case 'H':
          e.preventDefault();
          if (!currentItem) break;
          let newItem = currentItem;
          if (currentItem.parentId) {
            for (let i = currentIndex - 1; i >= 0; i--) {
              if (visibleItems[i].depth === currentItem.depth - 1) {
                setSelectedKey(visibleItems[i].key);
                scrollSelectedIntoView(i);
                newItem = visibleItems[i];
                break;
              }
            }
          }
          setExpandedIds((prev) =>
            updateRecursiveState(newItem.id, false, prev),
          );
          return;

        // Go up without collapsing
        case 'h':
        case 'p':
        case 'ArrowLeft': {
          e.preventDefault();
          if (!currentItem || !currentItem.parentId) return;

          // Always go to parent, never collapse the current node
          for (let i = currentIndex - 1; i >= 0; i--) {
            if (visibleItems[i].depth === currentItem.depth - 1) {
              newIndex = i;
              break;
            }
          }
          break;
        }

        // Go down and expand all
        case 'L':
          e.preventDefault();
          if (currentItem && currentItem.hasChildren) {
            setExpandedIds((prev) =>
              updateRecursiveState(currentItem.id, true, prev),
            );
          }
          return;
        case 'l':
        case 'ArrowRight': {
          e.preventDefault();
          if (!currentItem) return;
          if (!expandedIds.has(currentItem.id) && currentItem.hasChildren) {
            setExpandedIds((prev) => {
              const next = new Set(prev);
              next.add(currentItem.id);
              return next;
            });
          } else if (
            expandedIds.has(currentItem.id) &&
            currentIndex + 1 < visibleItems.length
          ) {
            newIndex = currentIndex + 1;
          }
          break;
        }

        // Go to top
        case 'Home':
          newIndex = 0;
          e.preventDefault();
          break;

        // Go to bottom
        case 'End':
          newIndex = visibleItems.length - 1;
          e.preventDefault();
          break;
      }

      if (newIndex !== currentIndex && visibleItems[newIndex]) {
        setSelectedKey(visibleItems[newIndex].key);
        scrollSelectedIntoView(newIndex);
      }
    },
    [visibleItems, selectedKey, expandedIds, scrollSelectedIntoView, graph],
  );

  const toggleKey = useCallback(
    (key: string) => {
      const item = visibleItems.find((i) => i.key === key);
      if (item) {
        setExpandedIds((prev) => {
          const next = new Set(prev);
          if (next.has(item.id)) next.delete(item.id);
          else next.add(item.id);
          return next;
        });
      }
    },
    [visibleItems],
  );

  return {
    visibleItems,
    selectedKey,
    setSelectedKey,
    expandedIds,
    toggleKey,
    handleKeyDown,
    searchQuery,
    setSearchQuery,
  };
}

function transitiveDescendents(
  graph: Graph,
  startIds: string | string[],
): Set<string> {
  const descendants = new Set<string>();
  const stack = Array.isArray(startIds) ? [...startIds] : [startIds];
  const visited = new Set<string>(stack);

  while (stack.length > 0) {
    const id = stack.pop()!;
    const node = graph.nodes[id];
    if (node) {
      node.children.forEach((childId) => {
        if (!visited.has(childId)) {
          visited.add(childId);
          descendants.add(childId);
          stack.push(childId);
        }
      });
    }
  }
  return descendants;
}
