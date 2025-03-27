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

import { Box, CircularProgress, ListItemText, MenuItem } from '@mui/material';
import {
  GridToolbarExportContainer,
  useGridApiContext,
  GridCsvExportMenuItemProps,
} from '@mui/x-data-grid';
import { useQuery, UseQueryResult } from '@tanstack/react-query';
import { useNotifications } from '@toolpad/core/useNotifications';
import { useMemo } from 'react';

import {
  getFilters,
  stringifyFilters,
} from '@/fleet/components/filter_dropdown/search_param_utils/search_param_utils';
import { useOrderByParam } from '@/fleet/hooks/order_by';
import { useFleetConsoleClient } from '@/fleet/hooks/prpc_clients';
import { getErrorMessage } from '@/fleet/utils/errors';
import { exportBlob } from '@/fleet/utils/export';
import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';
import {
  ExportDevicesToCSVRequest,
  ExportDevicesToCSVResponse,
} from '@/proto/go.chromium.org/infra/fleetconsole/api/fleetconsolerpc/service.pb';

const FILE_NAME = 'fleet_console_devices';

interface ExportButtonProps {
  anyRowsSelected: boolean;
}

type CSVExportMenuItemProps = GridCsvExportMenuItemProps & {
  anyRowsSelected: boolean;
};

function CSVExportAllMenuItem(props: GridCsvExportMenuItemProps) {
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
    }),
  );
  const exportCSVQuery: UseQueryResult<ExportDevicesToCSVResponse, unknown> =
    useQuery({
      queryKey: request.queryKey,
      queryFn: request.queryFn,
      enabled: false,
      retry: 1,
    });

  const { hideMenu } = props;

  const notifications = useNotifications();

  return (
    <MenuItem
      disabled={exportCSVQuery.isFetching}
      onClick={async () => {
        const result = await exportCSVQuery.refetch();

        if (result.isError) {
          notifications.show(
            `An error occurred during CSV export: ${getErrorMessage(result.error, 'csv export')}`,
            {
              severity: 'error',
              autoHideDuration: 3000,
            },
          );
        }

        const csvData = result.data?.csvData;

        if (csvData !== undefined) {
          const blob = new Blob([csvData], {
            type: 'text/csv',
          });

          exportBlob(blob, props?.options?.fileName || FILE_NAME, 'csv');
        }

        // Hide the export menu after the export
        hideMenu?.();
      }}
    >
      <Box>
        <ListItemText primary="Export all (CSV)" />
        {exportCSVQuery.isFetching && (
          <CircularProgress
            size={24}
            sx={{
              position: 'absolute',
              top: '50%',
              left: '50%',
              marginTop: '-12px',
              marginLeft: '-12px',
            }}
          />
        )}
      </Box>
    </MenuItem>
  );
}

export function CSVExportMenuItem({
  anyRowsSelected,
  ...props
}: CSVExportMenuItemProps) {
  const apiRef = useGridApiContext();
  const { hideMenu, options, ...other } = props;

  return (
    <MenuItem
      onClick={() => {
        apiRef.current.exportDataAsCsv(options);
        hideMenu?.();
      }}
      {...other}
    >
      {anyRowsSelected ? 'Export selected (CSV)' : 'Export current page (CSV)'}
    </MenuItem>
  );
}

export function ExportButton({ anyRowsSelected }: ExportButtonProps) {
  return (
    <GridToolbarExportContainer>
      <CSVExportAllMenuItem options={{ fileName: FILE_NAME }} />
      <CSVExportMenuItem
        anyRowsSelected={anyRowsSelected}
        options={{ fileName: FILE_NAME }}
      />
    </GridToolbarExportContainer>
  );
}
