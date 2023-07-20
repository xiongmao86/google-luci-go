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

import Box from '@mui/material/Box';
import debounce from 'lodash-es/debounce';
import { ChangeEvent, useCallback, useMemo, useState } from 'react';
import { useParams, useSearchParams } from 'react-router-dom';

import { PageMeta } from '@/common/components/page_meta';
import { UiPage } from '@/common/constants';

import { SearchInput } from '../search_input';
import { DEFAULT_TEST_PROJECT } from '../search_redirection_loader';

import { TestList } from './test_list';

export const TestSearch = () => {
  const { project } = useParams();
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
      600
    );
  }, [setSearchQuery]);

  const handleSearchQueryChange = (
    e: ChangeEvent<HTMLTextAreaElement | HTMLInputElement>
  ) => {
    setPendingSearchQuery(e.target.value);
    executeSearch(e.target.value);
  };

  const selectedProject = project || DEFAULT_TEST_PROJECT;

  return (
    <Box sx={{ px: 6, py: 5 }}>
      <PageMeta
        title="Test search"
        project={selectedProject}
        selectedPage={UiPage.TestHistory}
      />
      <SearchInput
        placeholder="Search tests in the specified project"
        onInputChange={handleSearchQueryChange}
        value={pendingSearchQuery}
      />
      <Box sx={{ mt: 5 }}>
        <TestList searchQuery={searchQuery} project={selectedProject} />
      </Box>
    </Box>
  );
};
