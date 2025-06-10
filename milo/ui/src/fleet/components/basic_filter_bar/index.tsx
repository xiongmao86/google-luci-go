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

import { useMemo } from 'react';

import { BasicListFilterButton } from '@/fleet/components/basic_list_filter_button';
import { DeviceListSelectedChip } from '@/fleet/components/device_table/device_list_selected_chip';
import { OptionCategory, SelectedOptions } from '@/fleet/types';

export const BasicFilterBar = ({
  filterOptions,
  selectedOptions,
  onSelectedOptionsChange,
  isLoading,
  commonOptions,
}: {
  filterOptions: OptionCategory[];
  selectedOptions: SelectedOptions;
  onSelectedOptionsChange: (newSelectedOptions: SelectedOptions) => void;
  isLoading?: boolean;
  commonOptions?: string[];
}) => {
  const sortedFilterOptions = useMemo(
    () => elevateSelectedFiltersToTheTop(filterOptions, selectedOptions),
    [filterOptions, selectedOptions],
  );

  return (
    <div
      css={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}
    >
      <BasicListFilterButton
        filterOptions={sortedFilterOptions}
        selectedOptions={selectedOptions}
        onSelectedOptionsChange={onSelectedOptionsChange}
        isLoading={isLoading}
        commonOptions={commonOptions}
      />
      {Object.entries(selectedOptions).map(
        ([optionKey, optionValues]) =>
          optionValues?.length > 0 && (
            <DeviceListSelectedChip
              key={`selected-chip-${optionKey}`}
              filterOptions={sortedFilterOptions}
              isLoading={isLoading ?? false}
              onSelectedOptionsChange={onSelectedOptionsChange}
              selectedOptions={selectedOptions}
              optionKey={optionKey}
              optionValues={optionValues}
            />
          ),
      )}
    </div>
  );
};

function elevateSelectedFiltersToTheTop(
  filterOptions: OptionCategory[],
  selectedOptions: SelectedOptions,
): OptionCategory[] {
  // Unselected filters are also considered for reorganizing,
  // as they are included in the selectedOptions with an empty array.
  return filterOptions.map((filter) => {
    if (filter.value in selectedOptions) {
      filter.options.sort((a, b) => {
        const aIsSelected = selectedOptions[filter.value].includes(a.value);
        const bIsSelected = selectedOptions[filter.value].includes(b.value);
        if (aIsSelected && !bIsSelected) return -1;
        if (!aIsSelected && bIsSelected) return 1;

        return a.value.localeCompare(b.value);
      });
    }

    return filter;
  });
}
