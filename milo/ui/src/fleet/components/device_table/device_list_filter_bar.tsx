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

import { Alert, Box } from '@mui/material';
import { useMemo, useState } from 'react';

import { SearchInput } from '@/common/components/search_input';
import { OptionCategory, SelectedOptions } from '@/fleet/types';

import { SelectedChip } from '../filter_dropdown/selected_chip';

import { DeviceListFilterButton } from './device_list_filter_button';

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

const DeviceListSearchBar = ({
  filterOptions,
  onSelectedOptionsChange,
  isLoading,
}: {
  filterOptions: OptionCategory[];
  onSelectedOptionsChange: (newSelectedOptions: SelectedOptions) => void;
  isLoading?: boolean;
}) => {
  const [searchQuery, setSearchQuery] = useState<string>('');
  const [message, setMessage] = useState<string>('');

  const parseSearchQuery = (searchQuery: string) => {
    const parts = searchQuery.split(':');
    if (parts.length === 2) {
      // "key:value" format
      return parts;
    } else if (parts.length === 1) {
      // "value" only format; default key is "id"
      return ['id', searchQuery];
    } else {
      // Any other case is considered invalid
      throw new Error('Invalid query format.');
    }
  };

  const handleSearch = (newSearchQuery: string) => {
    setMessage('');
    setSearchQuery(newSearchQuery);
    if (!newSearchQuery) {
      return;
    }

    let query;
    try {
      query = parseSearchQuery(newSearchQuery);
    } catch (error) {
      setMessage((error as Error).message);
      return;
    }
    if (!query[1]) {
      // No filter value specified yet
      return;
    }

    const values = filterOptions.filter(
      (o) => query[0] == o.label || query[0] == o.value,
    )[0].options;
    // Match prefixes too
    const matches = values
      .filter((o) => o.value.toLocaleLowerCase().startsWith(query[1]))
      .map((o) => o.value);
    if (matches.length) {
      onSelectedOptionsChange({ [query[0]]: matches });
    } else {
      setMessage('No device matching the given filters found');
    }
  };

  return (
    <Box sx={{ px: 1, py: 0, maxWidth: '500px' }}>
      <SearchInput
        initDelayMs={300}
        onValueChange={handleSearch}
        size="small"
        value={searchQuery}
        placeholder="Search devices"
        disabled={isLoading}
      />
      {message && <Alert severity="warning">{message}</Alert>}
    </Box>
  );
};

export const DeviceListFilterBar = ({
  filterOptions,
  selectedOptions,
  onSelectedOptionsChange,
  isLoading,
}: {
  filterOptions: OptionCategory[];
  selectedOptions: SelectedOptions;
  onSelectedOptionsChange: (newSelectedOptions: SelectedOptions) => void;
  isLoading?: boolean;
}) => {
  const sortedFilterOptions = useMemo(
    () => elevateSelectedFiltersToTheTop(filterOptions, selectedOptions),
    [filterOptions, selectedOptions],
  );

  return (
    <div css={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
      {sortedFilterOptions.map(
        (option, idx) =>
          option.options?.some((o2) =>
            selectedOptions[option.value]?.includes(o2.value),
          ) && (
            <SelectedChip
              option={option}
              key={`selected-chip-${idx}`}
              selectedOptions={selectedOptions}
              onSelectedOptionsChange={onSelectedOptionsChange}
              isLoading={isLoading}
            />
          ),
      )}
      <DeviceListFilterButton
        filterOptions={sortedFilterOptions}
        selectedOptions={selectedOptions}
        onSelectedOptionsChange={onSelectedOptionsChange}
        isLoading={isLoading}
      />

      <DeviceListSearchBar
        filterOptions={sortedFilterOptions}
        onSelectedOptionsChange={onSelectedOptionsChange}
        isLoading={isLoading}
      />
    </div>
  );
};
