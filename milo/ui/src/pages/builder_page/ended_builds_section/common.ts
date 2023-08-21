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

import { createSearchStateContext } from '@/generic_libs/hooks/use_search_state';

const DEFAULT_PAGE_SIZE = 25;

export interface SearchParamsState {
  readonly pageSize: number;
  readonly pageToken: string;
  readonly createdBefore: DateTime | null;
}

export const { SearchStateProvider, useSearchState, useGetSearchStateURL } =
  createSearchStateContext<SearchParamsState>({
    keys: ['limit', 'cursor', 'createdBefore'],
    fromKV: (params: Record<string, string | null>) => {
      return {
        pageSize: Number(params['limit'] || DEFAULT_PAGE_SIZE),
        pageToken: params['cursor'] || '',
        createdBefore: params['createdBefore']
          ? DateTime.fromSeconds(Number(params['createdBefore']))
          : null,
      };
    },
    toKV: ({ pageSize, pageToken, createdBefore }: SearchParamsState) => {
      return {
        limit: pageSize !== DEFAULT_PAGE_SIZE ? String(pageSize) : null,
        cursor: pageToken || null,
        createdBefore: createdBefore ? String(createdBefore.toSeconds()) : null,
      };
    },
  });
