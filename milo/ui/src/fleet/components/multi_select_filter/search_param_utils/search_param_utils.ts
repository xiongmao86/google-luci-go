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

import _ from 'lodash';

import { SelectedFilters } from '../types';

const FILTERS_PARAM_KEY = 'filters';

// The input is expected to follow AIP-160
// for now it's limited to be in the form value1.value1 = true value2.value2 = true ...
export const parseFilters = (param: string): SelectedFilters =>
  param
    .replace(/\s=\s/g, '=')
    .split(/\s/)
    .filter((s) => s !== '')
    .map((s) => s.split('=')[0].split('.'))
    .reduce<SelectedFilters>((acc, [v1, v2]) => {
      return {
        ...acc,
        [v1]: {
          ...acc[v1],
          [v2]: true,
        },
      };
    }, {});

export const stringifyFilters = (filters: SelectedFilters): string => {
  return Object.entries(filters)
    .map(([lvl1Key, lvl2Entries]) =>
      Object.entries(lvl2Entries ?? [])
        .map(([lvl2Key, value]) =>
          value ? `${lvl1Key}.${lvl2Key} = true` : '',
        )
        .join(' '),
    )
    .join(' ');
};

export function getFilters(params: URLSearchParams) {
  const status = params.get(FILTERS_PARAM_KEY);
  return status ? parseFilters(status) : {};
}

export function filtersUpdater(newFilters: SelectedFilters) {
  return (params: URLSearchParams) => {
    const searchParams = new URLSearchParams(params);
    if (Object.keys(newFilters).length === 0) {
      searchParams.delete(FILTERS_PARAM_KEY);
    } else {
      searchParams.set(FILTERS_PARAM_KEY, stringifyFilters(newFilters));
    }
    return searchParams;
  };
}
