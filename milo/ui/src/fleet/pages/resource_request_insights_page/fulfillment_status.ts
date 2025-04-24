// Copyright 2025 The LUCI Authors.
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

import { OptionValue } from '@/fleet/types/option';
import { SortedElement, fuzzySort } from '@/fleet/utils/fuzzy_sort';
import { ResourceRequest_Status } from '@/proto/go.chromium.org/infra/fleetconsole/api/fleetconsolerpc/service.pb';

export const fulfillmentStatusMap = {
  [ResourceRequest_Status.NOT_STARTED]: {
    key: 'NOT_STARTED',
    displayValue: 'Not Started',
  },
  [ResourceRequest_Status.IN_PROGRESS]: {
    key: 'IN_PROGRESS',
    displayValue: 'In Progress',
  },
  [ResourceRequest_Status.COMPLETED]: {
    key: 'COMPLETED',
    displayValue: 'Completed',
  },
} as const satisfies Record<
  ResourceRequest_Status,
  { key: string; displayValue: string }
>;

export const getFulfillmentStatusScoredOptions = (
  searchQuery: string,
): SortedElement<OptionValue>[] => {
  const statuses = [
    ResourceRequest_Status.NOT_STARTED,
    ResourceRequest_Status.IN_PROGRESS,
    ResourceRequest_Status.COMPLETED,
  ];

  return fuzzySort(searchQuery)(
    statuses.map(
      (s) =>
        ({
          value: fulfillmentStatusMap[s].key,
          label: fulfillmentStatusMap[s].displayValue,
        }) as OptionValue,
    ),
    (o) => o.label,
  );
};
