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
import { GridToolbarContainer } from '@mui/x-data-grid';

import { MultiSelectFilter } from '../multi_select_filter';

import { ColumnsButton } from './columns_button';

export function Toolbar() {
  return (
    <GridToolbarContainer sx={{ padding: 0 }}>
      {/* <div
        css={{
          width: '100%',
          height: '60px',
          // padding: '0px 10px',
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          gap: 8,
        }}
      >
        <MultiSelectFilter
          filterOptions={[]}
          selectedOptions={undefined}
          setSelectedOptions={undefined}
        />
        <Box sx={{ flexGrow: 1 }} />
        <ColumnsButton />
      </div> */}
    </GridToolbarContainer>
  );
}
