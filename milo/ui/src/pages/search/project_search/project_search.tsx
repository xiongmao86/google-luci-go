// Copyright 2023 The LUCI Authors.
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

import { Alert, Typography } from '@mui/material';
import Box from '@mui/material/Box';
import { ChangeEvent, useState } from 'react';
import { useDebounce } from 'react-use';

import { useAuthState } from '@/common/components/auth_state_provider';
import { PageMeta } from '@/common/components/page_meta';
import { UiPage } from '@/common/constants';
import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';

import { SearchInput } from '../search_input';

import { ProjectList } from './project_list';

export const ProjectSearch = () => {
  const [searchParams, setSearchParams] = useSyncedSearchParams();
  const searchQuery = searchParams.get('q') || '';
  const [pendingSearchQuery, setPendingSearchQuery] = useState(searchQuery);
  const authState = useAuthState();

  useDebounce(
    () => {
      if (pendingSearchQuery === '') {
        searchParams.delete('q');
      } else {
        searchParams.set('q', pendingSearchQuery);
      }
      setSearchParams(searchParams);
    },
    300,
    [pendingSearchQuery],
  );

  const handleSearchQueryChange = (
    e: ChangeEvent<HTMLTextAreaElement | HTMLInputElement>,
  ) => {
    setPendingSearchQuery(e.target.value);
  };

  return (
    <Box
      className="project-search"
      sx={{ px: 6, py: 5, maxWidth: '950px', margin: '0 auto' }}
    >
      <PageMeta
        title={UiPage.ProjectSearch}
        selectedPage={UiPage.ProjectSearch}
      />
      <SearchInput
        placeholder="Filter projects"
        onInputChange={handleSearchQueryChange}
        value={pendingSearchQuery}
        autoFocus={true}
      />
      <Box sx={{ mt: 5, mb: 10 }}>
        <ProjectList searchQuery={searchQuery} />
      </Box>
      {authState.identity == 'anonymous:anonymous' && (
        <Alert severity="info">
          Can&apos;t see the project you expected? Try logging in.
        </Alert>
      )}
      <Typography>
        <p>
          <strong>Welcome to LUCI,</strong> the{' '}
          <em>Layered Universal Continuous Integration</em> system.
        </p>
        <p>
          LUCI is used for building and testing some of the largest open source
          projects at Google, such as Chrome and ChromeOS.
        </p>
        <p>
          If you are a Googler, you can find docs, on-boarding and more at{' '}
          <a
            target="_blank"
            href="https://goto.google.com/luci"
            rel="noreferrer"
          >
            go/luci
          </a>
          .
        </p>
      </Typography>
    </Box>
  );
};
