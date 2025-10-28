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

import UnfoldLessIcon from '@mui/icons-material/UnfoldLess';
import UnfoldMoreIcon from '@mui/icons-material/UnfoldMore';
import { Box, IconButton } from '@mui/material';
import { Handle, NodeProps, Position } from 'reactflow';

export interface CollapsibleNodeData {
  label: string;
  /** Whether this node is currently collapsed (hiding its children). */
  isCollapsed?: boolean;
  /**
   * Whether this node has children that CAN be collapsed.
   * To be collapsible, this node must also be the ONLY parent for its children.
   */
  canCollapse?: boolean;
  /** Callback to toggle collapse state. */
  onToggleCollapse?: (nodeId: string) => void;
}

const ICON_BUTTON_STYLE = {
  padding: '2px',
  position: 'absolute',
  right: '2px',
  top: '50%',
  transform: 'translateY(-50%)',
  zIndex: 10,
  backgroundColor: 'rgba(255, 255, 255, 0.5)',
  '&:hover': {
    backgroundColor: 'rgba(255, 255, 255, 0.8)',
  },
};

/**
 * A custom React Flow node that renders a standard label but includes an
 * expand/collapse button if the node has children and is the only parent.
 */
export function CollapsibleNode({
  id,
  data,
  sourcePosition = Position.Right,
  targetPosition = Position.Left,
}: NodeProps<CollapsibleNodeData>) {
  const handleToggle = (e: React.MouseEvent) => {
    e.stopPropagation(); // Prevent opening inspector panel on click
    data.onToggleCollapse?.(id);
  };

  return (
    <Box sx={{ position: 'relative' }}>
      {/* Target Handle (Incoming) - Hidden but functional for Dagre layout */}
      <Handle
        type="target"
        position={targetPosition}
        isConnectable={false}
        style={{ visibility: 'hidden' }}
      />

      {/* Node Label Container */}
      <Box
        sx={{
          flexGrow: 1,
          overflow: 'hidden',
          textOverflow: 'ellipsis',
          whiteSpace: 'nowrap',
          // Add padding to the right so text doesn't overlap the collapse button
          paddingRight: data.canCollapse ? '24px' : '0px',
        }}
        title={data.label}
      >
        {data.label}
      </Box>

      {/* Expand/Collapse Toggle */}
      {data.canCollapse && (
        <IconButton
          onClick={handleToggle}
          size="small"
          sx={ICON_BUTTON_STYLE}
          aria-label={data.isCollapsed ? 'expand' : 'collapse'}
        >
          {data.isCollapsed ? (
            <UnfoldMoreIcon sx={{ fontSize: '16px' }} />
          ) : (
            <UnfoldLessIcon sx={{ fontSize: '16px' }} />
          )}
        </IconButton>
      )}

      {/* Source Handle (Outgoing) - Hidden but functional */}
      <Handle
        type="source"
        position={sourcePosition}
        isConnectable={false}
        style={{ visibility: 'hidden' }}
      />
    </Box>
  );
}
