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

import { KeyboardEvent, useCallback } from 'react';

import { FlatTreeItem, Graph } from './build_tree';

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

export function useKeyboardNavigation(
  visibleItems: FlatTreeItem[],
  selectedKey: string | null,
  setSelectedKey: (key: string | null) => void,
  expandedIds: Set<string>,
  setExpandedIds: (ids: Set<string>) => void,
  graph: Graph,
) {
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

        // Toggle collapse / collapse all
        case 'O':
        case 'o':
        case 'Enter':
        case ' ': {
          // handle shift / O case as Toggle collapse/expand all
          if (e.shiftKey || 'O' === e.key) {
            e.preventDefault();
            if (currentItem) {
              const isCurrentlyExpanded = expandedIds.has(currentItem.id);
              setExpandedIds(
                updateRecursiveState(
                  currentItem.id,
                  !isCurrentlyExpanded,
                  expandedIds,
                ),
              );
            }
            return;
          }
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
          setExpandedIds(updateRecursiveState(newItem.id, false, expandedIds));
          return;

        // Go up without collapsing
        case 'h':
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
            setExpandedIds(
              updateRecursiveState(currentItem.id, true, expandedIds),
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
    [
      visibleItems,
      selectedKey,
      expandedIds,
      scrollSelectedIntoView,
      graph,
      setExpandedIds,
      setSelectedKey,
    ],
  );

  return { handleKeyDown };
}
