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

import ChevronRightIcon from '@mui/icons-material/ChevronRight';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import {
  Box,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  IconButton,
  Paper,
  Typography,
  useTheme,
} from '@mui/material';
import { useVirtualizer } from '@tanstack/react-virtual';
import { useMemo, useRef, useState, useCallback, ReactNode } from 'react';

import { ColumnDefinition, RowData } from './tree_table';

interface VirtualTreeTableProps {
  data: RowData[];
  columns: ColumnDefinition[];
  // Optional props to control expansion state from the parent.  If not provided the
  // VirtualTreeTable will manage its own expansion state.
  expandedRowIds?: Set<string>;
  onExpandedRowIdsChange?: (newExpandedIds: Set<string>) => void;
  // React nodes to put in a TableRow/TableCell above the column headers.
  // Intended for filter bar or similar.
  headerChildren?: ReactNode;
  placeholder?: string;
}

// Helper to flatten the tree into a list of visible rows
const flattenTree = (
  nodes: RowData[],
  expandedIds: Set<string>,
  depth = 0,
): (RowData & { depth: number })[] => {
  let flatList: (RowData & { depth: number })[] = [];
  for (const node of nodes) {
    flatList.push({ ...node, depth });
    if (node.children?.length && expandedIds.has(node.id)) {
      flatList = flatList.concat(
        flattenTree(node.children, expandedIds, depth + 1),
      );
    }
  }
  return flatList;
};

/**
 * A reusable, virtualized tree table component for displaying hierarchical data.
 * It supports custom column rendering and managing expanded rows.
 * The expansion state can be controlled externally via `expandedRowIds` and `onExpandedRowIdsChange` props.
 */
export function VirtualTreeTable({
  data,
  columns,
  expandedRowIds: controlledExpandedIds,
  onExpandedRowIdsChange,
  headerChildren,
  placeholder = 'No data to display.',
}: VirtualTreeTableProps) {
  const theme = useTheme();
  const parentRef = useRef<HTMLDivElement>(null);

  // The component's internal state for when it's uncontrolled.
  const [internalExpandedIds, setInternalExpandedIds] = useState<Set<string>>(
    new Set(),
  );
  // Determine if the component is in controlled mode.
  const isControlled = controlledExpandedIds !== undefined;
  // Use the appropriate set of IDs (from props if controlled, from state if not).
  const expandedRowIds = isControlled
    ? controlledExpandedIds
    : internalExpandedIds;

  const handleToggleExpand = useCallback(
    (rowId: string) => {
      const newExpanded = new Set(expandedRowIds);
      if (newExpanded.has(rowId)) {
        newExpanded.delete(rowId);
      } else {
        newExpanded.add(rowId);
      }

      if (isControlled) {
        onExpandedRowIdsChange?.(newExpanded);
      } else {
        setInternalExpandedIds(newExpanded);
      }
    },
    [isControlled, expandedRowIds, onExpandedRowIdsChange],
  );

  const flatRows = useMemo(
    () => flattenTree(data, expandedRowIds),
    [data, expandedRowIds],
  );

  const rowVirtualizer = useVirtualizer({
    count: flatRows.length,
    getScrollElement: () => parentRef.current,
    estimateSize: () => 37, // Row height (36px) + border (1px)
    overscan: 20,
  });

  return (
    <TableContainer
      ref={parentRef}
      component={Paper}
      sx={{
        height: '600px',
        overflowY: 'auto',
        borderRadius: '8px',
        backgroundColor: theme.palette.background.paper,
        border: `1px solid ${theme.palette.divider}`,
        borderCollapse: 'collapse',
      }}
    >
      <Table
        stickyHeader
        size="small"
        aria-label="tree table"
        sx={{ tableLayout: 'fixed' }}
      >
        <TableHead>
          {headerChildren && (
            <TableRow
              sx={{
                minHeight: '36px',
              }}
            >
              <TableCell colSpan={columns.length}>{headerChildren}</TableCell>
            </TableRow>
          )}
          <TableRow>
            {columns.map((column) => (
              <TableCell
                key={column.id}
                align={column.align || 'left'}
                style={{
                  minWidth: column.minWidth || column.width || 'auto',
                  width: column.width || 'auto',
                }}
                sx={{
                  ...theme.typography.subtitle2,
                  borderTop: headerChildren
                    ? `1px solid ${theme.palette.divider}`
                    : 'none',
                  borderBottom: `1px solid ${theme.palette.divider}`,
                  padding: '6px 16px',
                }}
              >
                {column.label}
              </TableCell>
            ))}
          </TableRow>
        </TableHead>
        {flatRows.length > 0 ? (
          <TableBody
            style={{
              height: `${rowVirtualizer.getTotalSize()}px`,
              position: 'relative',
            }}
          >
            {rowVirtualizer.getVirtualItems().map((virtualRow) => {
              const row = flatRows[virtualRow.index];
              return (
                <TableRow
                  key={virtualRow.key}
                  ref={rowVirtualizer.measureElement}
                  hover
                  style={{
                    position: 'absolute',
                    top: 0,
                    left: 0,
                    width: '100%',
                    transform: `translateY(${virtualRow.start}px)`,
                    display: 'flex',
                  }}
                  sx={{
                    borderBottom:
                      virtualRow.index === flatRows.length - 1
                        ? 'none'
                        : `1px solid ${theme.palette.divider}`,
                  }}
                >
                  {columns.map((column, colIndex) => (
                    <TableCell
                      key={`${row.id}-${column.id}`}
                      align={column.align || 'left'}
                      sx={{
                        ...theme.typography.body2,
                        borderBottom: 'none',
                        padding: '6px 16px',
                        flex: 1,
                        minWidth: 0,
                        display: 'flex',
                        alignItems: 'center',
                      }}
                    >
                      {colIndex === 0 ? (
                        <Box
                          sx={{
                            display: 'flex',
                            alignItems: 'center',
                            paddingLeft: `${row.depth * 24}px`,
                            width: '100%',
                          }}
                        >
                          {row.children?.length ? (
                            <IconButton
                              size="small"
                              onClick={() => handleToggleExpand(row.id)}
                              sx={{ padding: 0, mr: 1 }}
                            >
                              {expandedRowIds.has(row.id) ? (
                                <ExpandMoreIcon />
                              ) : (
                                <ChevronRightIcon />
                              )}
                            </IconButton>
                          ) : (
                            <Box sx={{ width: '24px', mr: 1 }} />
                          )}
                          <Box sx={{ minWidth: 0 }}>
                            {column.renderCell
                              ? column.renderCell(row, theme)
                              : row[column.id]}
                          </Box>
                        </Box>
                      ) : (
                        <Box sx={{ minWidth: 0 }}>
                          {column.renderCell
                            ? column.renderCell(row, theme)
                            : row[column.id]}
                        </Box>
                      )}
                    </TableCell>
                  ))}
                </TableRow>
              );
            })}
          </TableBody>
        ) : (
          <TableBody>
            <TableRow>
              <TableCell
                colSpan={columns.length}
                align="center"
                sx={{ border: 0 }}
              >
                <Typography variant="body2" sx={{ padding: '20px' }}>
                  {placeholder}
                </Typography>
              </TableCell>
            </TableRow>
          </TableBody>
        )}
      </Table>
    </TableContainer>
  );
}
