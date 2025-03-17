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

import { OptionCategory } from '@/fleet/types';

export enum FilterType {
  TextField = 'TextField',
  DateTimeRange = 'DateTimeRange',
  MultiSelect = 'MultiSelect',
}

export interface FilterConfig {
  key: string;
  label: string;
  type: FilterType;
  options?: OptionCategory[];
}

export const filterConfiguration: Record<string, FilterConfig[]> = {
  resourceRequestInsights: [
    { key: 'rrid', label: 'RRID', type: FilterType.TextField },
    {
      key: 'resource_details',
      label: 'Resource Details',
      type: FilterType.TextField,
    },
    {
      key: 'fulfillment_status',
      label: 'Fulfillment Status',
      type: FilterType.MultiSelect,
      options: [
        {
          label: 'Fulfillment Status',
          value: 'fulfillment_status',
          options: [
            { label: 'Not Started', value: 'NOT_STARTED' },
            { label: 'In Progress', value: 'IN_PROGRESS' },
            { label: 'Completed', value: 'COMPLETED' },
          ],
        },
      ],
    },
  ],
  deviceList: [],
};
