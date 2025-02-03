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

import { ColumnsButton } from './columns_button';

export interface FleetToolbarProps {
  gridRef: React.MutableRefObject<GridApiCommunity>;
  gridSelection: GridRowSelectionModel;
}

/**
 * Custom data table toolbar styled for Fleet's expected usage.
 */
export function FleetToolbar({ gridRef, gridSelection }: FleetToolbarProps) {
  return (
    <GridToolbarContainer>
      {gridSelection.length ? (
        <Button
          color="primary"
          size="small"
          startIcon={<BuildIcon />}
          onClick={() => runAutorepair(gridSelection)}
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

/**
 * Calls UFS and runs the equivalent of `shivas repair <dut_name>` on the
 * items that the user has selected.
 * @param gridSelection The set of rows that the user has selected.
 */
function runAutorepair(gridSelection: GridRowSelectionModel) {
  console.log(gridSelection);
  return;
}

export const TEST_ONLY = {
  runAutorepair,
};
