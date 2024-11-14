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

import Box from '@mui/material/Box';
import {
  DataGrid,
  GridColDef,
  GridPaginationInitialState,
  GridSlots,
  GridToolbarColumnsButton,
  GridToolbarContainer,
} from '@mui/x-data-grid';
import { PropsFromSlot } from '@mui/x-data-grid/models';
import * as React from 'react';

// This is done for proper typing
// For more info refer to: https://mui.com/x/common-concepts/custom-components/#using-module-augmentation
declare module '@mui/x-data-grid' {
  interface ToolbarPropsOverrides {
    setColumnsButtonEl: React.Dispatch<
      React.SetStateAction<HTMLButtonElement | null>
    >;
  }
}

function CustomToolbar({
  setColumnsButtonEl,
}: PropsFromSlot<GridSlots['toolbar']>) {
  return (
    <GridToolbarContainer>
      <Box sx={{ flexGrow: 1 }} />
      <GridToolbarColumnsButton ref={setColumnsButtonEl} />
    </GridToolbarContainer>
  );
}

export const DataTable = ({
  columns,
  rows,
}: {
  columns: GridColDef[];
  rows: { [key: string]: string }[];
}) => {
  const [columnsButtonEl, setColumnsButtonEl] =
    React.useState<HTMLButtonElement | null>(null);

  const paginationModel: GridPaginationInitialState = {
    paginationModel: { page: 0, pageSize: 25 },
  };

  return (
    <DataGrid
      sx={{
        '& .MuiDataGrid-columnHeader': {
          backgroundColor: '#3c404326',
        },
        '& .MuiDataGrid-filler': {
          backgroundColor: '#3c404326',
        },
        '& .MuiDataGrid-columnSeparator': {
          color: '#ffffff',
        },
      }}
      slots={{
        toolbar: CustomToolbar,
      }}
      slotProps={{
        panel: {
          anchorEl: columnsButtonEl,
          placement: 'bottom-end',
        },
        toolbar: { setColumnsButtonEl },
      }}
      columns={columns}
      rows={rows}
      initialState={{
        pagination: paginationModel,
      }}
      disableRowSelectionOnClick
      disableColumnMenu
    />
  );
};
