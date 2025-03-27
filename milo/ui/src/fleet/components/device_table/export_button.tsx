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
  GridCsvExportMenuItemProps,
} from '@mui/x-data-grid';
import { useNotifications } from '@toolpad/core/useNotifications';

import { getErrorMessage } from '@/fleet/utils/errors';
import { exportAs } from '@/fleet/utils/export';

import { useExportData } from './use_export_data';

const FILE_NAME = 'fleet_console_devices';

interface ExportButtonProps {
  selectedRowIds: string[];
}

type CSVExportMenuItemProps = GridCsvExportMenuItemProps & {
  displayText: string;
  exportAll: boolean;
  selectedRowIds?: string[];
};

export function CSVExportMenuItem({
  displayText,
  exportAll,
  selectedRowIds,
  ...props
}: CSVExportMenuItemProps) {
  const notifications = useNotifications();
  const { hideMenu } = props;

  const { isFetching, refetch } = useExportData(exportAll, selectedRowIds);

  return (
    <MenuItem
      disabled={isFetching}
      onClick={async () => {
        const result = await refetch();

        if (result.isError) {
          notifications.show(
            `An error occurred during CSV export: ${getErrorMessage(result.error, 'csv export')}`,
            {
              severity: 'error',
              autoHideDuration: 3000,
            },
          );
        } else {
          const csvData = result.data?.csvData;
          if (csvData !== undefined) {
            const blob = new Blob([csvData], {
              type: 'text/csv',
            });

            exportAs(blob, 'csv', props?.options?.fileName);
          }
        }

        // Hide the export menu after the export
        hideMenu?.();
      }}
    >
      <Box>
        <ListItemText primary={displayText} />
        {isFetching && (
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

export function ExportButton({ selectedRowIds }: ExportButtonProps) {
  return (
    <GridToolbarExportContainer>
      <CSVExportMenuItem
        displayText="Export all (CSV)"
        exportAll={true}
        options={{ fileName: FILE_NAME }}
      />
      <CSVExportMenuItem
        displayText={
          selectedRowIds.length > 0
            ? 'Export selected (CSV)'
            : 'Export current page (CSV)'
        }
        exportAll={false}
        selectedRowIds={selectedRowIds}
        options={{ fileName: FILE_NAME }}
      />
    </GridToolbarExportContainer>
  );
}
