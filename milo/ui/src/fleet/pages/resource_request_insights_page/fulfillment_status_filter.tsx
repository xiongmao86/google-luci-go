// Copyright 2025 The LUCI Authors.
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

import { useEffect } from 'react';

import { OptionComponentProps } from '@/fleet/components/filter_dropdown/filter_dropdown';
import { OptionsMenu } from '@/fleet/components/filter_dropdown/options_menu';
import { ResourceRequest_Status } from '@/proto/go.chromium.org/infra/fleetconsole/api/fleetconsolerpc/service.pb';

import { fulfillmentStatusMap } from './fulfillment_status_map';
import { ResourceRequestInsightsOptionComponentProps } from './use_rri_filters';

export const FulfillmentStatusFilter = ({
  optionComponentProps: { onFiltersChange, onClose, filters },
}: OptionComponentProps<ResourceRequestInsightsOptionComponentProps>) => {
  useEffect(() => () => onClose(), [onClose]);

  return (
    <div css={{ marginTop: 8 }}>
      <OptionsMenu
        elements={[
          ResourceRequest_Status.NOT_STARTED,
          ResourceRequest_Status.IN_PROGRESS,
          ResourceRequest_Status.COMPLETED,
        ].map((statusKey) => {
          return {
            el: {
              label: fulfillmentStatusMap[statusKey].displayValue,
              value: fulfillmentStatusMap[statusKey].key,
            },
            matches: [],
            score: 0,
          };
        })}
        selectedElements={new Set(filters?.fulfillment_status ?? [])}
        flipOption={(value: string) => {
          onFiltersChange({
            ...filters,
            fulfillment_status: filters?.fulfillment_status?.includes(value)
              ? filters.fulfillment_status.filter((x) => x !== value)
              : [...(filters?.fulfillment_status ?? []), value],
          });
        }}
      />
    </div>
  );
};
