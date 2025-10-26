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
import {
  CSSProperties,
  KeyboardEvent,
  memo,
  useCallback,
  useMemo,
  useRef,
} from 'react';
import { Panel, PanelGroup, PanelResizeHandle } from 'react-resizable-panels';

import { useDeclareTabId } from '@/generic_libs/components/routed_tabs/context';
import { CheckView } from '@/proto/turboci/graph/orchestrator/v1/check_view.pb';
import { StageView } from '@/proto/turboci/graph/orchestrator/v1/stage_view.pb';

import { FakeGraphGenerator } from '../../fake_turboci_graph';
import { InspectorPanel } from '../inspector_panel/inspector_panel';

import {
  BuildVisualGraph,
  FlatTreeItem,
  GraphNode,
  NodeStatus,
  SubtreeSize,
  UseTreeNavigation,
} from './build_tree';

// --- Fake graph. Will need to be replaced with a real one eventually. ---
const graphGenerator = new FakeGraphGenerator({
  workPlanIdStr: 'test-plan',
  numBuilds: 30,
  avgTestsPerBuild: 3,
  numSourceChanges: 3,
});
const turboCiGraph = graphGenerator.generate();

// --- Components ---

const Icons = {
  // Grey for UI elements.
  ChevronRight: () => <span style={{ color: '#999' }}>▶</span>,
  ChevronDown: () => <span style={{ color: '#999' }}>▼</span>,
  // Green for success.
  Success: () => <span style={{ color: '#28a745' }}>✓</span>,
  // Red for failure.
  Failure: () => <span style={{ color: '#dc3545' }}>✗</span>,
  // Blue for running.
  Running: () => <span style={{ color: '#007bff' }}>↻</span>,
  // Light grey for pending.
  Pending: () => <span style={{ color: '#ccc' }}>•</span>,
  // Light grey for unknown.
  Unknown: () => <span style={{ color: '#ccc' }}>?</span>,
  // Grey for UI elements.
  More: () => <span style={{ color: '#999' }}>⋯</span>,
  // Grey for UI elements.
  Search: () => <span style={{ color: '#999' }}>🔍</span>,
};

const StatusIcon = ({ status }: { status: NodeStatus }) => {
  switch (status) {
    case 'COMPLETE':
      return <Icons.Success />;
    case 'RUNNING':
      return <Icons.Running />;
    case 'WAITING':
      return <Icons.Pending />;
    case 'PLANNED':
      return <Icons.Pending />;
    default:
      return <Icons.Unknown />;
  }
};

// Presentation component for a single row
const TreeRow = memo(
  ({
    item,
    node,
    index,
    isSelected,
    isExpanded,
    onClick,
    onToggle,
    subtreeSizeForRepeat,
    treeContainerRef,
  }: {
    item: FlatTreeItem;
    node: GraphNode;
    index: number;
    isSelected: boolean;
    isExpanded: boolean;
    onClick: () => void;
    onToggle: () => void;
    subtreeSizeForRepeat?: number;
    treeContainerRef: React.RefObject<HTMLDivElement | null>;
  }) => {
    const baseRowStyle: CSSProperties = {
      paddingLeft: `${item.depth * 24}px`,
      display: 'flex',
      alignItems: 'center',
      paddingTop: '4px',
      paddingBottom: '4px',
      cursor: 'pointer',
      fontFamily: 'sans-serif',
      fontSize: '14px',
      borderBottom: '1px solid #eee',
      outline: 'none',
      whiteSpace: 'nowrap',
    };

    // Gentle yellow for matches, standard blue for selection.
    // Selection overrides match background, but matches are bolded below.
    if (isSelected) {
      baseRowStyle.backgroundColor = '#e6f7ff';
      baseRowStyle.boxShadow = 'inset 3px 0 0 #1890ff';
    } else if (item.isMatch) {
      baseRowStyle.backgroundColor = '#fffce0';
    }

    if (item.isRepeated && !isExpanded) {
      return (
        <div
          id={`tree-row-${index}`}
          style={{
            ...baseRowStyle,
            color: '#888',
            fontStyle: 'italic',
            backgroundColor: isSelected ? '#e6f7ff' : '#fcfcfc',
          }}
          onClick={() => {
            onToggle();
            treeContainerRef.current?.focus();
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              e.stopPropagation();
              onToggle();
            }
          }}
          role="button"
          tabIndex={0}
        >
          <div
            style={{
              width: '20px',
              marginRight: '4px',
              display: 'flex',
              justifyContent: 'center',
              opacity: 0.5,
            }}
          >
            <Icons.More />
          </div>
          <div style={{ width: '32px' }}></div>
          <div>
            ... {subtreeSizeForRepeat} repeated{' '}
            {subtreeSizeForRepeat === 1 ? 'node' : 'nodes'}
          </div>
        </div>
      );
    }

    const rowStyle = {
      ...baseRowStyle,
      // Ensure repeated nodes that aren't selected/matched still get their faint grey bg
      backgroundColor:
        baseRowStyle.backgroundColor ||
        (item.isRepeated ? '#f9f9f9' : 'transparent'),
      opacity: item.isRepeated ? 0.8 : 1,
    };

    return (
      <Box
        id={`tree-row-${index}`}
        sx={{ '&:hover': { backgroundColor: 'action.hover' } }}
        style={rowStyle}
        // After any click action, we immediately move focus back to the
        // main tree container. This is crucial for ensuring keyboard
        // navigation shortcuts (which are handled by the container)
        // continue to work reliably. See the "Focus Management Strategy"
        // comment above the `Tree` component for a more detailed explanation.
        onClick={() => {
          onClick();
          treeContainerRef.current?.focus();
        }}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            e.stopPropagation();
            onClick();
          }
        }}
        role="button"
        tabIndex={0}
      >
        <div
          onClick={(e) => {
            e.stopPropagation();
            onToggle();
            treeContainerRef.current?.focus();
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              e.stopPropagation();
              onToggle();
            }
          }}
          role="button"
          tabIndex={0}
          style={{
            width: '20px',
            marginRight: '4px',
            display: 'flex',
            justifyContent: 'center',
            cursor: item.hasChildren ? 'pointer' : 'default',
          }}
        >
          {item.hasChildren && !item.isCycle ? (
            isExpanded ? (
              <Icons.ChevronDown />
            ) : (
              <Icons.ChevronRight />
            )
          ) : (
            <span style={{ color: '#eee' }}>•</span>
          )}
        </div>
        <div
          style={{
            width: '24px',
            marginRight: '8px',
            display: 'flex',
            justifyContent: 'center',
          }}
        >
          <StatusIcon status={node.status} />
        </div>
        <div style={{ flex: 1, display: 'flex', alignItems: 'baseline' }}>
          <span
            style={{
              fontWeight: item.isMatch
                ? 700
                : node.type === 'CHECK'
                  ? 600
                  : 400,
              marginRight: '8px',
            }}
          >
            {node.label}
          </span>
          {node.type === 'STAGE' && (
            <span style={{ fontSize: '12px', color: '#666' }}>[Stage]</span>
          )}
          {item.isCycle && (
            <span
              style={{ fontSize: '11px', color: '#999', marginLeft: '8px' }}
            >
              (cycle)
            </span>
          )}
        </div>
      </Box>
    );
  },
);
TreeRow.displayName = 'TreeRow';

// Focus Management Strategy:
// The main tree container (`treeContainerRef`) is the single source of truth for
// keyboard navigation. It has `tabIndex={0}` and an `onKeyDown` handler that
// implements all the navigation logic (j, k, h, l, etc.).
//
// Individual tree rows (`TreeRow`) are also interactive (`role="button"`) and
// are therefore required by accessibility standards (and lint rules) to be
// focusable (`tabIndex={0}`).
//
// This creates a potential problem: if a user clicks on a row, that row
// receives focus. When the row has focus, the main container's `onKeyDown`
// handler will not fire, and the navigation shortcuts will stop working.
//
// To solve this, whenever a row or any interactive element within it is
// clicked, we programmatically move focus *back* to the main tree container
// (`treeContainerRef.current?.focus()`). This ensures that the main `onKeyDown`
// handler is always active, while still allowing the rows to be individually
// focusable for accessibility purposes.
function Tree() {
  useDeclareTabId('tree');

  const graph = useMemo(() => {
    const stages = Object.values(turboCiGraph.stages) as StageView[];
    const checks = Object.values(turboCiGraph.checks) as CheckView[];
    return BuildVisualGraph(stages, checks);
  }, []);

  const {
    visibleItems,
    selectedKey,
    setSelectedKey,
    expandedIds,
    toggleKey,
    handleKeyDown,
    searchQuery,
    setSearchQuery,
  } = UseTreeNavigation({ graph });

  const searchInputRef = useRef<HTMLInputElement>(null);
  const treeContainerRef = useRef<HTMLDivElement>(null);

  const selectedItem = useMemo(() => {
    return visibleItems.find((item) => item.key === selectedKey);
  }, [visibleItems, selectedKey]);

  const selectedNode = useMemo(() => {
    return selectedItem ? graph.nodes[selectedItem.id] : undefined;
  }, [graph, selectedItem]);

  const onInspectorClose = useCallback(() => {
    setSelectedKey(null);
  }, [setSelectedKey]);

  const onTreeKeyDown = (e: KeyboardEvent) => {
    // '/' to focus search
    if (e.key === '/') {
      e.preventDefault();
      searchInputRef.current?.focus();
      return;
    }
    // ESC to clear active search and keep focus on tree
    if (e.key === 'Escape' && searchQuery) {
      e.preventDefault();
      setSearchQuery('');
      return;
    }
    handleKeyDown(e);
  };

  return (
    <div style={{ height: '80vh', display: 'flex', flexDirection: 'column' }}>
      <style>{`
      .kbd-shortcut {
        background-color: #eee;
        border-radius: 3px;
        padding: 1px 3px;
        font-family: monospace;
        font-size: 10px;
        border: 1px solid #ccc;
      }`}</style>

      <PanelGroup
        direction="horizontal"
        style={{ height: '100%', width: '100%' }}
      >
        <Panel
          id="tree"
          order={1}
          minSize={30}
          style={{ display: 'flex', flexDirection: 'column' }}
        >
          <div
            style={{
              padding: '15px',
              borderBottom: '1px solid #eee',
              flexShrink: 0,
            }}
          >
            <div style={{ marginBottom: '15px', position: 'relative' }}>
              <div
                style={{
                  position: 'absolute',
                  left: '10px',
                  top: '50%',
                  transform: 'translateY(-50%)',
                  pointerEvents: 'none',
                }}
              >
                <Icons.Search />
              </div>
              <input
                ref={searchInputRef}
                type="text"
                placeholder="Filter nodes... (/ to focus)"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                onKeyDown={(e) => {
                  // Enter freezes filter (by moving focus), ESC clears it.
                  if (e.key === 'Enter' || e.key === 'Escape') {
                    e.preventDefault();
                    if (e.key === 'Escape') {
                      setSearchQuery('');
                    }
                    treeContainerRef.current?.focus();
                  }
                }}
                style={{
                  width: '100%',
                  padding: '8px 8px 8px 34px',
                  border: '1px solid #ddd',
                  borderRadius: '4px',
                  outline: 'none',
                  boxShadow: searchQuery
                    ? '0 0 0 2px rgba(24,144,255,0.2)'
                    : 'none',
                  borderColor: searchQuery ? '#1890ff' : '#ddd',
                  transition: 'all 0.2s',
                }}
              />
            </div>

            <div style={{ fontSize: '12px', color: '#666', lineHeight: '1.5' }}>
              <div>
                <kbd className="kbd-shortcut">/</kbd> filter,{' '}
                <kbd className="kbd-shortcut">esc</kbd> clear filter,{' '}
                <kbd className="kbd-shortcut">enter</kbd> freeze filter
              </div>
              <div>
                <kbd className="kbd-shortcut">j</kbd> /{' '}
                <kbd className="kbd-shortcut">k</kbd> move,{' '}
                <kbd className="kbd-shortcut">h</kbd>/
                <kbd className="kbd-shortcut">l</kbd> collapse/expand,{' '}
                <kbd className="kbd-shortcut">o</kbd> toggle
              </div>
              <div>
                <kbd className="kbd-shortcut">J</kbd> /
                <kbd className="kbd-shortcut">K</kbd> next/prev sibling,{' '}
                <kbd className="kbd-shortcut">O</kbd> recursive toggle,{' '}
                <kbd className="kbd-shortcut">L</kbd> recursive expand,{' '}
                <kbd className="kbd-shortcut">H</kbd> go to parent
              </div>
            </div>
          </div>

          <div
            ref={treeContainerRef}
            tabIndex={0}
            role="tree"
            onKeyDown={onTreeKeyDown}
            style={{
              flex: 1,
              overflow: 'auto',
              outline: 'none',
            }}
          >
            {visibleItems.length === 0 ? (
              <div
                style={{ padding: '20px', color: '#666', textAlign: 'center' }}
              >
                {searchQuery
                  ? 'No nodes match your filter.'
                  : 'No graph data available.'}
              </div>
            ) : (
              visibleItems.map((item, index) => {
                const node = graph.nodes[item.id];
                const isCollapsedRepeat =
                  item.isRepeated && !expandedIds.has(item.id);
                const subtreeSize = isCollapsedRepeat
                  ? SubtreeSize(graph, item.id)
                  : undefined;

                return (
                  <TreeRow
                    key={item.key}
                    index={index}
                    item={item}
                    node={node}
                    isSelected={selectedKey === item.key}
                    isExpanded={expandedIds.has(item.id)}
                    subtreeSizeForRepeat={subtreeSize}
                    treeContainerRef={treeContainerRef}
                    onClick={() => setSelectedKey(item.key)}
                    onToggle={() => {
                      setSelectedKey(item.key);
                      toggleKey(item.key);
                    }}
                  />
                );
              })
            )}
          </div>
        </Panel>
        {selectedNode && (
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
                  borderLeft: '1px solid #eee',
                  borderRight: '1px solid #eee',
                }}
              >
                <Box
                  sx={{ width: '2px', height: '24px', bgcolor: 'divider' }}
                />
              </Box>
            </PanelResizeHandle>
            <Panel id="inspector" order={2} defaultSize={40} minSize={20}>
              <InspectorPanel
                nodeId={selectedNode.id}
                viewData={selectedNode.raw}
                onClose={onInspectorClose}
              />
            </Panel>
          </>
        )}
      </PanelGroup>
    </div>
  );
}

export { Tree as Component };
