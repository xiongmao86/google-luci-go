// Copyright 2022 The LUCI Authors.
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

import { Search } from '@mui/icons-material';
import {
  Box,
  FormControl,
  InputAdornment,
  MenuItem,
  Select,
  TextField,
} from '@mui/material';
import { debounce } from 'lodash-es';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';

import { BuilderList } from './builder_list';
import { TestList } from './test_list';

export enum SearchTarget {
  Builders = 'BUILDERS',
  Tests = 'TESTS',
}

export const DEFAULT_SEARCH_TARGET = SearchTarget.Builders;
export const DEFAULT_TEST_PROJECT = 'chromium';

const SEARCH_DELAY = Object.freeze({
  [SearchTarget.Builders]: 300,
  // Use a longer delay for tests because it triggers actual queries to the
  // server.
  [SearchTarget.Tests]: 600,
});

const SEARCH_HINT = Object.freeze({
  [SearchTarget.Builders]: 'Search builders in all projects',
  [SearchTarget.Tests]: 'Search tests in the specified project',
});

export function SearchPage() {
  const [searchParams, setSearchParams] = useSearchParams();

  const testProject = searchParams.get('tp') || DEFAULT_TEST_PROJECT;
  const setTestProject = (newTestProject: string) => {
    if (newTestProject === DEFAULT_TEST_PROJECT) {
      searchParams.delete('tp');
    } else {
      searchParams.set('tp', String(newTestProject));
    }
    setSearchParams(searchParams);
  };

  const [pendingTestProject, setPendingTestProject] = useState(testProject);

  const t = searchParams.get('t');
  const searchTarget = Object.values(SearchTarget).includes(t as SearchTarget)
    ? (t as SearchTarget)
    : DEFAULT_SEARCH_TARGET;
  const setSearchTarget = (newSearchTarget: SearchTarget) => {
    if (newSearchTarget === DEFAULT_SEARCH_TARGET) {
      searchParams.delete('t');
    } else {
      searchParams.set('t', newSearchTarget);
    }
    setSearchParams(searchParams);
  };

  const searchQuery = searchParams.get('q') || '';
  const setSearchQuery = useCallback(
    (newSearchQuery: string) => {
      if (newSearchQuery === '') {
        searchParams.delete('q');
      } else {
        searchParams.set('q', String(newSearchQuery));
      }
      setSearchParams(searchParams);
    },
    [searchParams, setSearchParams]
  );

  const [pendingSearchQuery, setPendingSearchQuery] = useState(searchQuery);

  const executeSearch = useMemo(() => {
    // Update the search query in the pageStore after a slight delay to avoid
    // updating the list or triggering network requests too frequently.
    return debounce(
      (newSearchQuery: string) => setSearchQuery(newSearchQuery),
      SEARCH_DELAY[searchTarget]
    );
  }, [setSearchQuery, searchTarget]);

  useEffect(() => {
    if (pendingSearchQuery !== searchQuery) {
      executeSearch(pendingSearchQuery);
    }
    // Execute search cancel the previous call automatically when the next call
    // is scheduled. However, when the search target is changed, executeSearch
    // itself is updated. Therefore we need to cancel the search explicitly.
    return () => executeSearch.cancel();
  }, [executeSearch, pendingSearchQuery, searchQuery]);

  return (
    <Box sx={{ px: 6, py: 5 }}>
      <Box
        sx={{ display: 'grid', mx: 20, gridTemplateColumns: 'auto auto 1fr' }}
      >
        <Select
          value={searchTarget}
          onChange={(e) => setSearchTarget(e.target.value as SearchTarget)}
          inputProps={{
            'data-testid': 'search-target',
          }}
          MenuProps={{ disablePortal: true }}
          size="small"
          sx={{
            '& .MuiOutlinedInput-notchedOutline': {
              borderRightColor: 'transparent',
              borderTopRightRadius: 0,
              borderBottomRightRadius: 0,
            },
          }}
        >
          <MenuItem value={SearchTarget.Builders}>Builders</MenuItem>
          <MenuItem value={SearchTarget.Tests}>Tests</MenuItem>
        </Select>
        {searchTarget === SearchTarget.Tests ? (
          <TextField
            label="project"
            value={pendingTestProject}
            onChange={(e) => setPendingTestProject(e.target.value)}
            onKeyDown={(e) => {
              if (!['Tab', 'Enter'].includes(e.key)) {
                return;
              }
              setTestProject(pendingTestProject);
            }}
            onBlur={() => setTestProject(pendingTestProject)}
            variant="outlined"
            size="small"
            inputProps={{
              'data-testid': 'project-input',
            }}
            sx={{
              width: '120px',
              marginLeft: '-1px',
              '& .MuiOutlinedInput-notchedOutline': {
                borderRightColor: 'transparent',
                borderRadius: 0,
              },
            }}
          />
        ) : (
          <Box></Box>
        )}
        <FormControl>
          <TextField
            value={searchQuery}
            placeholder={SEARCH_HINT[searchTarget]}
            onChange={(e) => setPendingSearchQuery(e.target.value)}
            variant="outlined"
            size="small"
            inputProps={{
              'data-testid': 'filter-input',
            }}
            InputProps={{
              startAdornment: (
                <InputAdornment position="start">
                  <Search />
                </InputAdornment>
              ),
            }}
            sx={{
              marginLeft: '-1px',
              '& .MuiOutlinedInput-notchedOutline': {
                borderTopLeftRadius: 0,
                borderBottomLeftRadius: 0,
              },
            }}
          />
        </FormControl>
      </Box>
      <Box sx={{ mt: 5 }}>
        {searchTarget === SearchTarget.Builders ? (
          <BuilderList searchQuery={searchQuery} />
        ) : (
          <TestList project={testProject} searchQuery={searchQuery} />
        )}
      </Box>
    </Box>
  );
}
