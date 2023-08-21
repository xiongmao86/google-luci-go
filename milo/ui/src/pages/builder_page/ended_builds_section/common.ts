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

import { DateTime } from 'luxon';

import { createSearchStateHook } from '@/generic_libs/hooks/use_search_state';

const DEFAULT_PAGE_SIZE = 25;

export interface SearchParamsState {
  readonly pageSize: number;
  readonly pageToken: string;
  readonly createdBefore: DateTime | null;
}

export function parseSearchState(params: URLSearchParams) {
  return {
    pageSize: Number(params.get('limit') || DEFAULT_PAGE_SIZE),
    pageToken: params.get('cursor') || '',
    createdBefore: params.has('createdBefore')
      ? DateTime.fromSeconds(Number(params.get('createdBefore')))
      : null,
  };
}

export function serializeSearchState(state: SearchParamsState) {
  const params = new URLSearchParams();
  if (state.pageSize !== DEFAULT_PAGE_SIZE) {
    params.set('limit', String(state.pageSize));
  }
  if (state.pageToken) {
    params.set('cursor', state.pageToken);
  }
  if (state.createdBefore) {
    params.set('createdBefore', String(state.createdBefore.toSeconds()));
  }
  return params;
}

export const useSearchState = createSearchStateHook<SearchParamsState>(
  parseSearchState,
  serializeSearchState
);
