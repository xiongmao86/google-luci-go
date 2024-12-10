// Copyright 2024 The LUCI Authors.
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
import CreateNewFolderIcon from '@mui/icons-material/CreateNewFolder';
import DriveFileMoveIcon from '@mui/icons-material/DriveFileMove';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import FolderDeleteIcon from '@mui/icons-material/FolderDelete';
import NotificationsPausedIcon from '@mui/icons-material/NotificationsPaused';
import {
  Box,
  Button,
  Checkbox,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  IconButton,
  Link,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TableSortLabel,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Fragment, useState } from 'react';

import { useNotifyAlertsClient } from '@/monitoringv2/hooks/prpc_clients';
import { GenericAlert, StructuredAlert } from '@/monitoringv2/util/alerts';
import { TreeJson, Bug } from '@/monitoringv2/util/server_json';
import {
  BatchUpdateAlertsRequest,
  UpdateAlertRequest,
} from '@/proto/go.chromium.org/luci/luci_notify/api/service/v1/alerts.pb';

import { AlertGroup } from '../alerts';

import { SelectGroupMenu } from './bug_menu';
import { BuildAlertRow } from './build_alert_row';
import { TestAlertRow } from './test_alert_row';

interface AlertTableProps {
  tree: TreeJson;
  alerts: StructuredAlert[];
  bug?: Bug;
  bugs: Bug[];
  group?: AlertGroup;
  groups: AlertGroup[];
  setGroups: (group: AlertGroup[]) => void;
  // Function to create a group.
  createGroup: (group: AlertGroup) => void;
  removeFromGroup: (group: AlertGroup, alertKeys: string[]) => void;
}

interface AlertRowsProps {
  alerts: StructuredAlert[];
  parentAlert?: GenericAlert;
  indent: number;
  bugs: Bug[];
  tree: TreeJson;
  expanded: { [alertPath: string]: boolean };
  setExpanded: (value: { [alertPath: string]: boolean }) => void;
  selectedAlertKeys: { [alertPath: string]: boolean };
  toggleSelectedAlertKey: (alertPath: string) => void;
}

type SortColumn = 'failure' | 'history';

/**
 * An AlertTable shows a list of alerts.  There are usually several on the page at once.
 */
export const AlertTable = ({
  tree,
  alerts,
  bugs,
  group,
  groups,
  setGroups,
  createGroup,
  removeFromGroup,
}: AlertTableProps) => {
  const [menuAnchorEl, setMenuAnchorEl] = useState<null | HTMLElement>(null);
  const [expanded, setExpanded] = useState({} as { [alert: string]: boolean });
  const [expandAll, setExpandAll] = useState(false);
  const [showCreateGroupDialog, setShowCreateGroupDialog] = useState(false);
  const [showRemoveFromGroupDialog, setShowRemoveFromGroupDialog] =
    useState(false);
  const [sortColumn, setSortColumn] = useState<SortColumn | undefined>(
    undefined,
  );
  const [sortDirection, setSortDirection] = useState<'asc' | 'desc'>('asc');
  const [selectedAlertKeys, setSelectedAlertKeys] = useState(
    {} as { [key: string]: boolean },
  );

  const createGroupAndUnselect = (group: AlertGroup) => {
    createGroup(group);
    setSelectedAlertKeys({});
  };
  const removeFromGroupAndUnselect = (
    group: AlertGroup,
    alertKeys: string[],
  ) => {
    removeFromGroup(group, alertKeys);
    setSelectedAlertKeys({});
  };
  const moveToGroupAndUnselect = (group: AlertGroup) => {
    const groupsCopy = groups.map((g) => {
      const groupCopy = {
        ...g,
        alertKeys: g.alertKeys.filter((k) => !selectedAlertKeys[k]),
      };
      if (g.id === group.id) {
        groupCopy.alertKeys.push(...Object.keys(selectedAlertKeys));
      }
      return groupCopy;
    });
    setGroups(groupsCopy);
    setSelectedAlertKeys({});
  };

  const queryClient = useQueryClient();
  const client = useNotifyAlertsClient();
  const silenceAllMutation = useMutation({
    mutationFn: (alerts: StructuredAlert[]) => {
      /* FIXME! do step and test alerts too. */
      // eslint-disable-next-line new-cap
      return client.BatchUpdateAlerts(
        BatchUpdateAlertsRequest.fromPartial({
          requests: alerts.map((a) =>
            UpdateAlertRequest.fromPartial({
              alert: {
                name: `alerts/${encodeURIComponent(a.alert.key)}`,
                // FIXME!
                bug: '0', // a.bug || '0',
                silenceUntil: `${a.alert.history[0].buildId || 0}`,
              },
            }),
          ),
        }),
      );
    },
    onSuccess: () => queryClient.invalidateQueries(),
  });
  if (!alerts) {
    return null;
  }
  const toggleExpandAll = () => {
    setExpanded(
      Object.fromEntries(alerts.map((a) => [a.alert.key, !expandAll])),
    );
    setExpandAll(!expandAll);
  };
  const isSilenced = (_alert: StructuredAlert): boolean => {
    // FIXME!
    return false; // (latestBuild(alert) || '') === alert.silenceUntil;
  };
  const sortAlerts = (alerts: StructuredAlert[]): StructuredAlert[] => {
    if (!sortColumn) {
      return alerts;
    }
    return alerts.sort((a, b) => {
      const aValue = sortValue(a, sortColumn);
      const bValue = sortValue(b, sortColumn);
      if (sortDirection === 'desc') {
        return aValue < bValue ? 1 : aValue > bValue ? -1 : 0;
      } else {
        return aValue < bValue ? -1 : aValue > bValue ? 1 : 0;
      }
    });
  };
  const sortedAlerts = [
    ...sortAlerts(alerts.filter((a) => !isSilenced(a))),
    ...sortAlerts(alerts.filter((a) => isSilenced(a))),
  ];

  const clickSortColumn = (column: SortColumn) => {
    if (sortColumn === column) {
      setSortDirection(sortDirection === 'asc' ? 'desc' : 'asc');
    } else {
      setSortColumn(column);
      setSortDirection('asc');
    }
  };

  const allSelected = Object.keys(selectedAlertKeys).length === alerts.length;
  const atLeastOneSelected = Object.keys(selectedAlertKeys).length > 0;
  const handleSelectAllAlerts = () => {
    if (allSelected || atLeastOneSelected) {
      setSelectedAlertKeys({});
    } else {
      setSelectedAlertKeys(
        Object.fromEntries(alerts.map((a) => [a.alert.key, true])),
      );
    }
  };
  const toggleSelectedAlertKey = (key: string) => {
    const copy = { ...selectedAlertKeys };
    if (copy[key]) {
      delete copy[key];
    } else {
      copy[key] = true;
    }
    setSelectedAlertKeys(copy);
  };

  const displayingGroup = !!group;

  return (
    <Table size="small">
      <TableHead>
        <TableRow>
          <TableCell width="32px" padding="none">
            <Checkbox
              checked={allSelected}
              indeterminate={!allSelected && atLeastOneSelected}
              onChange={handleSelectAllAlerts}
            />
            {/* <p>selected: {JSON.stringify(Object.keys(selectedAlertKeys))}</p> */}
          </TableCell>
          <TableCell width="32px" padding="none">
            <div css={{ display: 'flex' }}>
              <IconButton onClick={toggleExpandAll}>
                {expandAll ? <ExpandMoreIcon /> : <ChevronRightIcon />}
              </IconButton>
            </div>
          </TableCell>
          {atLeastOneSelected ? (
            <TableCell colSpan={4}>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: '4px' }}>
                <Tooltip title="Create group">
                  <IconButton onClick={() => setShowCreateGroupDialog(true)}>
                    <CreateNewFolderIcon />
                  </IconButton>
                </Tooltip>
                {showCreateGroupDialog ? (
                  <CreateGroupDialog
                    onClose={() => setShowCreateGroupDialog(false)}
                    alerts={alerts.filter(
                      (a) => selectedAlertKeys[a.alert.key],
                    )}
                    createGroup={createGroupAndUnselect}
                  />
                ) : null}

                <Tooltip title="Move to existing group">
                  <IconButton onClick={(e) => setMenuAnchorEl(e.currentTarget)}>
                    <DriveFileMoveIcon />
                  </IconButton>
                </Tooltip>
                <SelectGroupMenu
                  anchorEl={menuAnchorEl}
                  onClose={(group) => {
                    if (group) {
                      moveToGroupAndUnselect(group);
                    }
                    setMenuAnchorEl(null);
                  }}
                  groups={groups}
                />
                {displayingGroup ? (
                  <>
                    <Tooltip title="Remove from group">
                      <IconButton
                        onClick={() => setShowRemoveFromGroupDialog(true)}
                      >
                        <FolderDeleteIcon />
                      </IconButton>
                    </Tooltip>
                    {showRemoveFromGroupDialog ? (
                      <RemoveFromGroupDialog
                        onClose={() => setShowRemoveFromGroupDialog(false)}
                        alerts={alerts.filter(
                          (a) => selectedAlertKeys[a.alert.key],
                        )}
                        group={group}
                        removeFromGroup={removeFromGroupAndUnselect}
                      />
                    ) : null}
                  </>
                ) : null}
                <Tooltip title="Snooze until next build">
                  <IconButton onClick={() => silenceAllMutation.mutate(alerts)}>
                    <NotificationsPausedIcon />
                  </IconButton>
                </Tooltip>
                <div style={{ flexGrow: 1 }}></div>
                <Typography
                  style={{ paddingRight: '24px', fontWeight: 'bold' }}
                >
                  <Link
                    href={`/b/FIXME/blamelist`}
                    target="_blank"
                    rel="noreferrer"
                    onClick={(e) => e.stopPropagation()}
                  >
                    Combined blamelist: XX CLs
                  </Link>
                </Typography>
              </Box>
            </TableCell>
          ) : (
            <>
              <TableCell>
                <TableSortLabel
                  active={sortColumn === 'failure'}
                  onClick={() => clickSortColumn('failure')}
                  direction={sortDirection}
                >
                  Failure
                </TableSortLabel>
              </TableCell>
              <TableCell width="180px">
                <TableSortLabel
                  active={sortColumn === 'history'}
                  onClick={() => clickSortColumn('history')}
                  direction={sortDirection}
                >
                  History
                </TableSortLabel>
              </TableCell>
              <TableCell width="120px">First Failure</TableCell>
              <TableCell width="80px">Blamelist</TableCell>
            </>
          )}
        </TableRow>
      </TableHead>
      <TableBody>
        <AlertRows
          alerts={sortedAlerts}
          indent={0}
          bugs={bugs}
          tree={tree}
          expanded={expanded}
          setExpanded={setExpanded}
          selectedAlertKeys={selectedAlertKeys}
          toggleSelectedAlertKey={toggleSelectedAlertKey}
        />
      </TableBody>
    </Table>
  );
};

interface AlertRowsProps {
  alerts: StructuredAlert[];
  parentAlert?: GenericAlert;
  indent: number;
  bugs: Bug[];
  tree: TreeJson;
  expanded: { [alertPath: string]: boolean };
  setExpanded: (value: { [alertPath: string]: boolean }) => void;
  selectedAlertKeys: { [alertPath: string]: boolean };
  toggleSelectedAlertKey: (alertPath: string) => void;
}
const AlertRows = ({
  alerts,
  parentAlert,
  indent,
  bugs,
  tree,
  expanded,
  setExpanded,
  selectedAlertKeys,
  toggleSelectedAlertKey,
}: AlertRowsProps) => {
  return (
    <>
      {alerts.map((alert) => {
        const path = alert.alert.key;
        return (
          <Fragment key={path}>
            {alert.alert.kind === 'test' ? (
              <TestAlertRow
                bugs={bugs}
                tree={tree}
                alert={alert}
                expanded={expanded[path]}
                onExpand={() =>
                  setExpanded({ ...expanded, [path]: !expanded[path] })
                }
                parentAlert={parentAlert}
                indent={indent}
                selected={selectedAlertKeys[path] || false}
                toggleSelected={() => toggleSelectedAlertKey(path)}
              />
            ) : (
              <BuildAlertRow
                alert={alert}
                parentAlert={parentAlert}
                expanded={expanded[path]}
                onExpand={() =>
                  setExpanded({ ...expanded, [path]: !expanded[path] })
                }
                indent={indent}
                tree={tree}
                bugs={bugs}
                selected={selectedAlertKeys[path] || false}
                toggleSelected={() => toggleSelectedAlertKey(path)}
              />
            )}
            {expanded[path] && (
              <AlertRows
                alerts={alert.children}
                parentAlert={alert.alert}
                indent={indent + 1}
                bugs={bugs}
                tree={tree}
                expanded={expanded}
                setExpanded={setExpanded}
                selectedAlertKeys={selectedAlertKeys}
                toggleSelectedAlertKey={toggleSelectedAlertKey}
              />
            )}
          </Fragment>
        );
      })}
    </>
  );
};

const sortValue = (a: StructuredAlert, column: SortColumn): string | number => {
  switch (column) {
    case 'failure':
      return a.alert.key;
    case 'history':
      return a.alert.consecutiveFailures;
    default:
      throw new Error(`Unknown sort column: ${column}`);
  }
};

interface CreateGroupDialogProps {
  onClose: () => void;
  alerts: StructuredAlert[];
  createGroup: (group: AlertGroup) => void;
}

const CreateGroupDialog = ({
  onClose,
  alerts,
  createGroup,
}: CreateGroupDialogProps) => {
  const defaultTitleParts = longestCommonSubstring(
    alerts.map((a) => a.alert.key),
  )
    .split('/')
    .filter((s) => s);
  const defaultTitle = defaultTitleParts?.[defaultTitleParts.length - 1]
    .replace(/^[/.\s]+/, '')
    .replace(/[/.\s]+$/, '');
  const [name, setName] = useState(defaultTitle.length > 3 ? defaultTitle : '');
  const [statusMessage, setStatusMessage] = useState('Not yet investigated.');

  const group: AlertGroup = {
    id: 'abc',
    name,
    statusMessage,
    alertKeys: alerts.map((a) => a.alert.key),
  };
  return (
    <Dialog open onClose={onClose}>
      <DialogTitle>
        Create group from {alerts.length} alert{alerts.length > 1 ? 's' : ''}
      </DialogTitle>
      <DialogContent>
        <Box>
          <TextField
            label="Group name"
            sx={{ margin: '8px', width: '400px' }}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </Box>
        <Box>
          <TextField
            multiline
            rows={4}
            label="Status message"
            sx={{ margin: '8px', width: '400px' }}
            value={statusMessage}
            onChange={(e) => setStatusMessage(e.target.value)}
          />
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={() => onClose()}>Cancel</Button>
        <Button
          onClick={() => {
            createGroup(group);
            onClose();
          }}
        >
          Create
        </Button>
      </DialogActions>
    </Dialog>
  );
};

interface RemoveFromGroupDialogProps {
  onClose: () => void;
  group: AlertGroup;
  alerts: StructuredAlert[];
  removeFromGroup: (group: AlertGroup, alertKeys: string[]) => void;
}

const RemoveFromGroupDialog = ({
  onClose,
  alerts,
  group,
  removeFromGroup,
}: RemoveFromGroupDialogProps) => {
  return (
    <Dialog open onClose={onClose}>
      <DialogTitle>Remove alert{alerts.length > 1 ? 's' : ''}</DialogTitle>
      <DialogContent>
        Are you sure you want to remove{' '}
        {alerts.length > 1 ? `these ${alerts.length}` : 'this'} alert
        {alerts.length > 1 ? 's' : ''} from the group{' '}
        <strong>{group.name}</strong>?
      </DialogContent>
      <DialogActions>
        <Button onClick={() => onClose()}>Cancel</Button>
        <Button
          onClick={() => {
            removeFromGroup(
              group,
              alerts.map((a) => a.alert.key),
            );
            onClose();
          }}
        >
          Remove Alerts
        </Button>
      </DialogActions>
    </Dialog>
  );
};

// Find the longest common substring of a group of strings
const longestCommonSubstring = (strs: string[]): string => {
  if (!strs.length) {
    return '';
  }
  if (strs.length === 1) {
    return strs[0];
  }
  const shortest = strs.reduce((a, b) => (a.length <= b.length ? a : b));
  let longest = '';
  for (let i = 0; i < shortest.length; i++) {
    for (let j = i + 1; j <= shortest.length; j++) {
      const sub = shortest.substring(i, j);
      if (strs.every((str) => str.includes(sub))) {
        if (sub.length > longest.length) {
          longest = sub;
        }
      }
    }
  }
  return longest;
};
