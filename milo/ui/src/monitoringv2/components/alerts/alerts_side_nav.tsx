import FolderIcon from '@mui/icons-material/Folder';
import InboxIcon from '@mui/icons-material/Inbox';
import ParkIcon from '@mui/icons-material/Park';
import {
  Chip,
  Divider,
  List,
  ListItem,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  ListSubheader,
} from '@mui/material';

import { TreeJson } from '@/monitoring/util/server_json';
import { GenericAlert } from '@/monitoringv2/util/alerts';

import { AlertGroup } from './alerts';

interface AlertsSideNavProps {
  tree: TreeJson;
  selectedTab: string | null;
  setSelectedTab: (tab: string) => void;
  topLevelAlerts: GenericAlert[];
  ungroupedTopLevelAlerts: GenericAlert[];
  alertGroups: AlertGroup[];
}

export const AlertsSideNav = ({
  selectedTab,
  setSelectedTab,
  topLevelAlerts,
  ungroupedTopLevelAlerts,
  alertGroups,
}: AlertsSideNavProps) => {
  return (
    <>
      <List>
        <ListItem disablePadding>
          <ListItemButton>
            <ListItemIcon>
              <ParkIcon sx={{ color: 'var(--success-color)' }} />
            </ListItemIcon>
            <ListItemText
              primary="Tree Status"
              sx={{ color: 'var(--success-color)' }}
            />
            <Chip
              label="Open"
              variant="outlined"
              sx={{
                color: 'var(--success-color)',
                borderColor: 'var(--success-color)',
              }}
            />
          </ListItemButton>
        </ListItem>
        <Divider />
        <ListSubheader component="div" id="nested-list-subheader">
          Alerts
        </ListSubheader>
        <ListItem disablePadding>
          <ListItemButton
            selected={selectedTab === 'ungrouped'}
            onClick={() => setSelectedTab('ungrouped')}
          >
            <ListItemIcon>
              <InboxIcon />
            </ListItemIcon>
            <ListItemText primary="Ungrouped" />
            {/* FIXME: This chip logic needs to be updated! */}
            <Chip
              label={ungroupedTopLevelAlerts.length}
              variant={
                ungroupedTopLevelAlerts.length > 1 ? 'filled' : 'outlined'
              }
              color={ungroupedTopLevelAlerts.length > 1 ? 'primary' : undefined}
            />
          </ListItemButton>
        </ListItem>
        <ListItem disablePadding>
          <ListItemButton
            selected={selectedTab === 'all'}
            onClick={() => setSelectedTab('all')}
          >
            <ListItemIcon>
              <InboxIcon />
            </ListItemIcon>
            <ListItemText primary="All" />
            <Chip label={topLevelAlerts.length} variant="outlined" />
          </ListItemButton>
        </ListItem>
      </List>
      <Divider />
      <ListSubheader component="div" id="nested-list-subheader">
        Groups
      </ListSubheader>
      {alertGroups.map((group) => (
        <ListItem disablePadding key={group.id}>
          <ListItemButton
            selected={selectedTab === 'group:' + group.id}
            onClick={() => setSelectedTab('group:' + group.id)}
          >
            <ListItemIcon>
              <FolderIcon />
            </ListItemIcon>
            <ListItemText primary={group.name} />
            <Chip label={group.alertKeys.length} variant="outlined" />
          </ListItemButton>
        </ListItem>
      ))}
    </>
  );
};
