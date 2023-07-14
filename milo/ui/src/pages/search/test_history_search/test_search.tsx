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

import { useParams, useSearchParams } from 'react-router-dom';

import { PageMeta } from '@/common/components/page_meta';
import { UiPage } from '@/common/constants';

import { DEFAULT_TEST_PROJECT } from '../search_loader';
import { SearchWrapper } from '../search_wrapper';

import { TestList } from './test_list';

export const TestSearch = () => {
  const { project } = useParams();
  const [searchParams] = useSearchParams();

  const searchQuery = searchParams.get('q') || '';

  const selectedProject = project || DEFAULT_TEST_PROJECT;

  return (
    <SearchWrapper uiPage={UiPage.TestHistory}>
      <PageMeta
        title="Test search"
        project={selectedProject}
        selectedPage={UiPage.TestHistory}
      />
      <TestList searchQuery={searchQuery} project={selectedProject} />
    </SearchWrapper>
  );
};
