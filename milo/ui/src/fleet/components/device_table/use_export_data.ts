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

import { useGridApiContext } from '@mui/x-data-grid';
import { useQuery, UseQueryResult } from '@tanstack/react-query';
import { useMemo } from 'react';

import {
  getFilters,
  stringifyFilters,
} from '@/fleet/components/filter_dropdown/search_param_utils/search_param_utils';
import { useOrderByParam } from '@/fleet/hooks/order_by';
import { useFleetConsoleClient } from '@/fleet/hooks/prpc_clients';
import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';
import {
  ExportDevicesToCSVRequest,
  ExportDevicesToCSVResponse,
} from '@/proto/go.chromium.org/infra/fleetconsole/api/fleetconsolerpc/service.pb';

export const useExportData = (
  exportAll: boolean,
  selectedRowIds?: string[],
) => {
  const gridApi = useGridApiContext();
  const [searchParams] = useSyncedSearchParams();
  const client = useFleetConsoleClient();
  const [orderByParam] = useOrderByParam();

  const selectedOptions = useMemo(
    () => getFilters(searchParams),
    [searchParams],
  );

  const stringifiedSelectedOptions = selectedOptions.error
    ? ''
    : stringifyFilters(selectedOptions.filters);

  if (!exportAll && (!selectedRowIds || selectedRowIds.length === 0)) {
    // If nothing is selected, export the current page
    selectedRowIds = gridApi.current.getAllRowIds().map((id) => id as string);
  }

  const request = client.ExportDevicesToCSV.query(
    ExportDevicesToCSVRequest.fromPartial({
      columns: gridApi.current
        .getVisibleColumns()
        .filter((column) => column.field !== '__check__')
        .map((column) => ({
          name: column.field,
          displayName: column.headerName,
        })),
      orderBy: orderByParam,
      filter: stringifiedSelectedOptions,
      ids: exportAll ? undefined : selectedRowIds,
    }),
  );
  const query: UseQueryResult<ExportDevicesToCSVResponse, unknown> = useQuery({
    queryKey: request.queryKey,
    queryFn: request.queryFn,
    enabled: false,
    retry: 1,
  });

  return query;
};
