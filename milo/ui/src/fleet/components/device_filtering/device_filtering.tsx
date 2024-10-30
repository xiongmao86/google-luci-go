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

import ArrowDropDownIcon from '@mui/icons-material/ArrowDropDown';
import { Chip } from '@mui/material';
import { useState } from 'react';

import { AddFilterDropdown } from './add_filter_dropdown';
import { FILTER_OPTIONS } from './mock_data';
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

export function SelectedChip({
  option,
  filterOptions,
  setFilterOptions,
}: {
  option: FilterOption;
  filterOptions: FilterOption[];
  setFilterOptions: React.Dispatch<React.SetStateAction<FilterOption[]>>;
}) {
  const [anchorEl, setAnchorEL] = useState<HTMLElement | null>(null);

  return (
    <>
      <Chip
        onClick={(event) => setAnchorEL(event.currentTarget)}
        label={
          <p style={{ display: 'flex', alignItems: 'center' }}>
            <span
              style={{
                overflow: 'hidden',
                textOverflow: 'ellipsis',
              }}
            >
              {`${option.options?.length} | [ ${option.label} ]: ${option?.options
                ?.filter((o) => o.selected)
                ?.map((o) => o.label)
                .join(', ')} `}
            </span>
            <ArrowDropDownIcon />
          </p>
        }
        sx={{
          maxWidth: 300,
        }}
        color="primary"
        onDelete={(_) =>
          setFilterOptions(
            filterOptions.map((opt) =>
              opt.value !== option.value
                ? opt
                : {
                    ...opt,
                    options: opt?.options?.map((opt2) => ({
                      ...opt2,
                      selected: false,
                    })),
                  },
            ),
          )
        }
      />
      <AddFilterDropdown
        filterOptions={filterOptions}
        setFilterOptions={setFilterOptions}
        anchorEl={anchorEl}
        setAnchorEL={setAnchorEL}
      />
    </>
  );
}

// TODO this should take the options as props
export const DeviceFiltering = () => {
  const [filterOptions, setFilterOptions] = useState(FILTER_OPTIONS);

  return (
    <div style={{ display: 'flex', gap: 5, flexWrap: 'wrap' }}>
      {filterOptions.map(
        (option, idx) =>
          option?.selected ||
          (option.options?.some((x) => x.selected) && (
            <SelectedChip
              option={option}
              key={`selected-chip-${idx}`}
              filterOptions={filterOptions}
              setFilterOptions={setFilterOptions}
            />
          )),
      )}
      <AddFilterButton
        filterOptions={filterOptions}
        setFilterOptions={setFilterOptions}
      />
    </div>
  );
};
