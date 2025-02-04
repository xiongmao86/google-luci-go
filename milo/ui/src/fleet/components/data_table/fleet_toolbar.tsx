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

import BuildIcon from '@mui/icons-material/Build';
import { Box, Button } from '@mui/material';
import {
  GridRowSelectionModel,
  GridToolbarContainer,
  GridToolbarExport,
} from '@mui/x-data-grid';
import { GridApiCommunity } from '@mui/x-data-grid/internals';
import { v4 as uuidv4 } from 'uuid';

import { useBatchedBuildsClient } from '@/build/hooks/prpc_clients';
import { ScheduleBuildRequest } from '@/proto/go.chromium.org/luci/buildbucket/proto/builds_service.pb';

import { ColumnsButton } from './columns_button';

export interface FleetToolbarProps {
  gridRef: React.MutableRefObject<GridApiCommunity>;
  gridSelection: GridRowSelectionModel;
}

// Based on: https://source.chromium.org/chromium/infra/infra_superproject/+/main:infra/go/src/infra/libs/skylab/buildbucket/bb.go;l=26
const TASK_PRIORITY = 4;

/**
 * Custom data table toolbar styled for Fleet's expected usage.
 */
export function FleetToolbar({ gridRef, gridSelection }: FleetToolbarProps) {
  const bbClient = useBatchedBuildsClient();

  const runAutorepair = () => {
    gridSelection.forEach((rowId) => {
      const sessionId = uuidv4();
      const resp = bbClient.ScheduleBuild(
        ScheduleBuildRequest.fromPartial({
          requestId: `${sessionId}-${rowId}`,
          builder: {
            project: 'os',
            bucket: 'labpack_runner',
            builder: 'repair',
          },
          priority: TASK_PRIORITY,
          dimensions: [
            {
              key: 'dut_name',
              value: `${rowId}`,
            },
          ],
          tags: [
            {
              key: 'dut-name',
              value: `${rowId}`,
            },
            {
              key: 'admin-session',
              value: sessionId,
            },
            {
              key: 'task',
              value: 'recovery',
            },
            {
              key: 'client',
              value: 'fleet-console',
            },
            {
              key: 'version',
              value: 'prod',
            },
            {
              key: 'qs_account',
              value: 'unmanaged_p0',
            },
          ],
        }),
      );
      console.log(resp);
    });
    return;
  };

  return (
    <GridToolbarContainer>
      {gridSelection.length ? (
        <Button
          color="primary"
          size="small"
          startIcon={<BuildIcon />}
          onClick={runAutorepair}
        >
          Run autorepair
        </Button>
      ) : (
        <></>
      )}
      <GridToolbarExport printOptions={{ disableToolbarButton: true }} />
      <Box sx={{ flexGrow: 1 }} />
      <ColumnsButton gridRef={gridRef} />
    </GridToolbarContainer>
  );
}
