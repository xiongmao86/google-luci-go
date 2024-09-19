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
import './groups_list.css';

import Alert from '@mui/material/Alert';
import AlertTitle from '@mui/material/AlertTitle';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import CircularProgress from '@mui/material/CircularProgress';
//import List from '@mui/material/List';
import { FixedSizeList, ListChildComponentProps } from 'react-window';
//import {GroupsListItem, GroupsItemProps} from './groups_list_item';
import {AutoSizer} from 'react-virtualized';

import TextField from '@mui/material/TextField';
import { useQuery } from '@tanstack/react-query';
import { useAuthServiceClient } from '@/authdb/hooks/prpc_clients';
import { AuthGroup } from '@/proto/go.chromium.org/luci/auth_service/api/rpcpb/groups.pb';
import {useState, forwardRef, useImperativeHandle} from 'react';
import ListItem from '@mui/material/ListItem';
import ListItemText from '@mui/material/ListItemText';
import ListItemButton from '@mui/material/ListItemButton';
import LockIcon from '@mui/icons-material/Lock';
import IconButton from '@mui/material/IconButton';


interface GroupsListProps {
  selectedChanged: (name: string) => void;
  createFormSelected: (selected: boolean) => void;
}

export interface GroupsListElement {
  selectFirstGroup: () => void;
}

export const GroupsList = forwardRef<GroupsListElement, GroupsListProps>(
  (
  {selectedChanged, createFormSelected }, ref
  ) => {
  const [filteredGroups, setFilteredGroups] = useState<AuthGroup[]>();
  const [selectedGroup, setSelectedGroup] = useState<string>("");

  const renderRow = (props: ListChildComponentProps) => {
    const { index, style } = props;
    let group = allGroups[index];
    let selected = (group.name == selectedGroup)
    return (
      <ListItem disablePadding sx={{maxWidth:'95vw'}} style={{...style, ...{backgroundColor: group.callerCanModify ? 'white': '#ECECEC'}}} key={index}>
      <ListItemButton
       onClick={() => setSelected(group.name)}
       selected={selected}
        >
        <ListItemText
            primary={group.name}
            secondary={group.description}
            data-testid="groups_item_list_item_text"
            secondaryTypographyProps={{
              style: {
                whiteSpace: 'nowrap',
                overflow: 'hidden',
                textOverflow: 'ellipsis'
            }
        }}
        />
      {!group.callerCanModify &&
      <IconButton>
          <LockIcon />
      </IconButton>
      }
      </ListItemButton>
    </ListItem>
    );
  }

  useImperativeHandle(ref, () => ({
    selectFirstGroup: () => {
      if (allGroups[0]) {
        setSelected(allGroups[0].name);
      }
    },
  }));

  const setSelected = (name: string) => {
    createFormSelected(false);
    selectedChanged(name);
    setSelectedGroup(name);
  };

  const client = useAuthServiceClient();
  const {
    isLoading,
    isError,
    data: response,
    error,
  } = useQuery({
    ...client.ListGroups.query({}),
    onSuccess: (response) => {
      if (selectedGroup == "") {
        setSelected(response?.groups[0].name);
      }
    },
    refetchOnWindowFocus: false,
  })
  const allGroups: readonly AuthGroup[] = response?.groups || [];
  if (isLoading) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center">
        <CircularProgress />
      </Box>
    );
  }

  if (isError) {
    return (
      <div className="section" data-testid="groups-list-error">
        <Alert severity="error">
          <AlertTitle>Failed to load groups list</AlertTitle>
          <Box sx={{ padding: '1rem' }}>{`${error}`}</Box>
        </Alert>
      </div>
    );
  }

  const changeSearchQuery = (query: string) => {
    setFilteredGroups(allGroups.filter(group => group.name.includes(query.toLowerCase())));
  }
  const groups = (filteredGroups) ? filteredGroups : allGroups;
  return (
    <>
    <Box sx={{ p: 2 }}>
      <TextField
        id="outlined-basic"
        label="Search for an existing group"
        variant="outlined"
        style={{ width: '100%' }}
        onChange={e => changeSearchQuery(e.target.value)} />
    </Box>
    <Box>
      <Button variant="contained" disableElevation sx={{ m: '16px', mt: 0 }} data-testid='create-button' onClick={() => createFormSelected(true)}>
        Create Group
      </Button>
    </Box>
    <Box sx={{ display: 'flex', height: '100%', width: '100%', bgcolor: 'background.paper'}}    >
      <FixedSizeList
        height={1500}
        width={1500}
        itemSize={60}
        itemCount={allGroups.length}
        overscanCount={5}
        >
        {renderRow}
      </FixedSizeList>
    </Box>
    <AutoSizer>
    {({height, width}) => (
      <div style={{height: height, width: width}}>Hello</div>
    )}
  </AutoSizer>,
    </>
  );
}
);