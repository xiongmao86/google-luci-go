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

import { Chip } from '@mui/material';
import { useState } from 'react';

import { AddFilterDropdown } from './add_filter_dropdown';
import { FilterOption } from './types';

export function AddFilterButton({
  filterOptions,
  setFilterOptions,
}: {
  filterOptions: FilterOption[];
  setFilterOptions: React.Dispatch<React.SetStateAction<FilterOption[]>>;
}) {
  const [anchorEl, setAnchorEL] = useState<HTMLElement | null>(null);

  return (
    <>
      <Chip
        onClick={(event) => setAnchorEL(event.currentTarget)}
        label="+ add filter"
      ></Chip>
      <AddFilterDropdown
        filterOptions={filterOptions}
        setFilterOptions={setFilterOptions}
        anchorEl={anchorEl}
        setAnchorEL={setAnchorEL}
      />
    </>
  );
}
