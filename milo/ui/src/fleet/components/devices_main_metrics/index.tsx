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

import ErrorIcon from '@mui/icons-material/Error';
import WarningIcon from '@mui/icons-material/Warning';
import { UseQueryResult } from '@tanstack/react-query';
import { useNavigate } from 'react-router-dom';

import { colors } from '@/fleet/theme/colors';
import { SelectedOptions } from '@/fleet/types';
import { getErrorMessage } from '@/fleet/utils/errors';
import { addOrUpdateQueryParam } from '@/fleet/utils/search_param';
import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';
import { CountDevicesResponse } from '@/proto/go.chromium.org/infra/fleetconsole/api/fleetconsolerpc/service.pb';

import {
  FILTERS_PARAM_KEY,
  stringifyFilters,
} from '../filter_dropdown/search_param_utils/search_param_utils';
import { MainMetrics, MainMetricsProps } from '../main_metrics/main_metrics';

interface DevicesMainMetricsProps {
  countQuery: UseQueryResult<CountDevicesResponse, unknown>;
  selectedFilters: SelectedOptions | undefined;
}

// TODO: b/393624377 - Refactor this component to make it easier to test.
export function DevicesMainMetrics({
  countQuery,
  selectedFilters,
}: DevicesMainMetricsProps) {
  selectedFilters = selectedFilters ?? {};
  const [searchParams, _] = useSyncedSearchParams();
  const navigate = useNavigate();

  /**
   * @param filterName name of the filter, ex. state
   * @param filterValue array of filter values, ex. DEVICE_STATE_LEASED
   * @returns will return URL query part with filters and existing parameters, like sorting
   */
  const applyFilter = (filterName: string, filterValue: string[]) => () => {
    navigate(
      '?' +
        addOrUpdateQueryParam(
          searchParams,
          FILTERS_PARAM_KEY,
          stringifyFilters({
            ...selectedFilters,
            [filterName]: filterValue,
          }).toString(),
        ),
    );
  };

  const metrics: MainMetricsProps['loloMetrics'] = [
    {
      title: 'Total',
      metrics: [
        {
          name: 'Devices',
          value: countQuery.data?.total,
        },
      ],
    },
    {
      title: 'Lease state',
      metrics: [
        {
          name: 'Leased',
          value: countQuery.data?.taskState?.busy,
          total: countQuery.data?.total,
          onClick: applyFilter('state', ['DEVICE_STATE_LEASED']),
        },
        {
          name: 'Available',
          value: countQuery.data?.taskState?.idle,
          total: countQuery.data?.total,
          onClick: applyFilter('state', ['DEVICE_STATE_AVAILABLE']),
        },
      ],
    },
    {
      title: 'Device State',
      metrics: [
        {
          name: 'Ready',
          value: countQuery.data?.deviceState?.ready,
          total: countQuery.data?.total,
          onClick: applyFilter('labels.dut_state', ['ready']),
        },
        {
          name: 'Need repair',
          value: countQuery.data?.deviceState?.needRepair,
          total: countQuery.data?.total,
          Icon: (
            <WarningIcon
              sx={{ color: colors.yellow[900], marginTop: '-2px' }}
            />
          ),
          onClick: applyFilter('labels.dut_state', ['needs_repair']),
        },
        {
          name: 'Repair failed',
          value: countQuery.data?.deviceState?.repairFailed,
          total: countQuery.data?.total,
          Icon: <ErrorIcon sx={{ color: colors.red[600] }} />,
          onClick: applyFilter('labels.dut_state', ['repair_failed']),
        },
        {
          name: 'Need manual repair',
          value: countQuery.data?.deviceState?.needManualRepair,
          total: countQuery.data?.total,
          Icon: <ErrorIcon sx={{ color: colors.red[600] }} />,
          onClick: applyFilter('labels.dut_state', ['needs_manual_repair']),
        },
      ],
    },
  ];

  return (
    <MainMetrics
      isLoading={countQuery.isLoading}
      errorMessage={
        countQuery.isError
          ? getErrorMessage(countQuery.error, 'get the main metrics')
          : undefined
      }
      loloMetrics={metrics}
    />
  );
}
