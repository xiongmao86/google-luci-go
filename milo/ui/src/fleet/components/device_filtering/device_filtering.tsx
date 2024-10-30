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

import { useState } from 'react';

import { AddFilterButton } from './add_filter_button';
import { FILTER_OPTIONS } from './mock_data';
import { SelectedChip } from './selected_chip';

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
