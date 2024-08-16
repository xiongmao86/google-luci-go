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

import {
  searchParamUpdater,
  useSyncedSearchParams,
} from '@/generic_libs/hooks/synced_search_params';

const ALERT_FILTER_PARAM = 'q';

export function useFilterQuery() {
  const [searchParams] = useSyncedSearchParams();
  return searchParams.get(ALERT_FILTER_PARAM);
}

export function useUpdateFilter() {
  const [_, setURLSearchParams] = useSyncedSearchParams();
  return [
    (value: string) => {
      setURLSearchParams(searchParamUpdater(ALERT_FILTER_PARAM, value));
    },
  ];
}
