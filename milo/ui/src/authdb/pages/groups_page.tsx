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

import '../components/groups_list.css';

import Box from '@mui/material/Box';
import Grid from '@mui/material/Grid';
import Paper from '@mui/material/Paper';
import { useState, createRef } from 'react';

import { GroupsForm } from '@/authdb/components/groups_form';
import { GroupsFormNew } from '@/authdb/components/groups_form_new';
import { GroupsList } from '@/authdb/components/groups_list';
import { GroupsListElement } from '@/authdb/components/groups_list';
import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { TrackLeafRoutePageView } from '@/generic_libs/components/google_analytics';
import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';

export function GroupsPage() {
  const [showCreateForm, setShowCreateForm] = useState<boolean>();
  const listRef = createRef<GroupsListElement>();
  const [searchParams, setSearchParams] = useSyncedSearchParams();

  const selectionChanged = (name: string) => {
    const searchParams = new URLSearchParams();
    searchParams.set('name', name);
    setSearchParams(searchParams);
  };

  const onDeletedGroup = () => {
    listRef.current?.selectFirstGroup();
  };

  return (
    <Paper className="groups-container-paper">
      <Grid container className="groups-container">
        <Grid
          item
          xs={4}
          className="container-left"
          sx={{ display: 'flex', flexDirection: 'column' }}
        >
          <GroupsList
            ref={listRef}
            selectionChanged={selectionChanged}
            createFormSelected={(selected) => setShowCreateForm(selected)}
            selected={searchParams.get('name') || ''}
          />
        </Grid>
        <Grid
          item
          xs={8}
          className="container-right"
          sx={{ display: 'flex', flexDirection: 'column' }}
        >
          <Box className="groups-details-container">
            {showCreateForm ? (
              <GroupsFormNew />
            ) : (
              <>
                {searchParams && (
                  <GroupsForm
                    key={searchParams.get('name')}
                    name={searchParams.get('name') || ''}
                    onDelete={onDeletedGroup}
                  />
                )}
              </>
            )}
          </Box>
        </Grid>
      </Grid>
    </Paper>
  );
}

export function Component() {
  return (
    <TrackLeafRoutePageView contentGroup="authdb-group">
      <RecoverableErrorBoundary
        // See the documentation in `<LoginPage />` to learn why we handle error
        // this way.
        key="authdb-group"
      >
        <GroupsPage />
      </RecoverableErrorBoundary>
    </TrackLeafRoutePageView>
  );
}
