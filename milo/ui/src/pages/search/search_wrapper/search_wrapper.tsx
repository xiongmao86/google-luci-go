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
import { Box, FormControl, InputAdornment, TextField } from '@mui/material';
import { debounce } from 'lodash-es';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';

import { UiPage } from '@/common/constants';

export enum SearchTarget {
  Builders = 'BUILDERS',
  Tests = 'TESTS',
}

export const DEFAULT_TEST_PROJECT = 'chromium';

type SearchUiPage = UiPage.BuilderSearch | UiPage.TestHistory;

const SEARCH_DELAY = new Map<SearchUiPage, number>([
  [UiPage.BuilderSearch, 300],
  // Use a longer delay for tests because it triggers actual queries to the
  // server.
  [UiPage.TestHistory, 600],
]);

const SEARCH_HINT = new Map<SearchUiPage, string>([
  [UiPage.BuilderSearch, 'Search builders in all projects'],
  [UiPage.TestHistory, 'Search tests in the specified project'],
]);

interface Props {
  uiPage: SearchUiPage;
  children: React.ReactNode;
}

export function SearchWrapper({ children, uiPage }: Props) {
  const [searchParams, setSearchParams] = useSearchParams();

  const searchQuery = searchParams.get('q') || '';
  const [pendingSearchQuery, setPendingSearchQuery] = useState(searchQuery);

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

  const executeSearch = useMemo(() => {
    // Update the search query in the state after a slight delay to avoid
    // updating the list or triggering network requests too frequently.
    return debounce(
      (newSearchQuery: string) => setSearchQuery(newSearchQuery),
      SEARCH_DELAY.get(uiPage)
    );
  }, [setSearchQuery, uiPage]);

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
      <Box sx={{ display: 'grid', mx: 20, gridTemplateColumns: '1fr' }}>
        <FormControl>
          <TextField
            value={pendingSearchQuery}
            placeholder={SEARCH_HINT.get(uiPage)}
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
      <Box sx={{ mt: 5 }}>{children}</Box>
    </Box>
  );
}
