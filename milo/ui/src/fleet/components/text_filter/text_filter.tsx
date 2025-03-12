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

import { useState } from 'react';

import { SelectedOptions } from '@/fleet/types';

import { FilterChip } from './filter_chip';

// Helper function to add a text filter value to SelectedOptions
const addTextFilterToSelectedOptions = (
  selectedOptions: SelectedOptions,
  filterKey: string,
  textValue: string,
): SelectedOptions => {
  return {
    ...selectedOptions,
    [filterKey]: [...(selectedOptions[filterKey] || []), textValue.trim()],
  };
};

// Helper function to remove a text filter value from SelectedOptions
const removeTextFilterFromSelectedOptions = (
  selectedOptions: SelectedOptions,
  filterKey: string,
  textValue: string,
): SelectedOptions => {
  const updatedFilters = {
    ...selectedOptions,
    [filterKey]: selectedOptions[filterKey]?.filter((val) => val !== textValue),
  };

  if (updatedFilters[filterKey]?.length === 0) {
    delete updatedFilters[filterKey];
  }

  return updatedFilters;
};

export const TextFilter = ({
  selectedOptions,
  onSelectedOptionsChange,
  placeholder,
}: {
  selectedOptions: SelectedOptions;
  onSelectedOptionsChange: (newSelectedOptions: SelectedOptions) => void;
  placeholder?: string;
}) => {
  const [inputValue, setInputValue] = useState('');

  const handleInputChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    setInputValue(event.target.value);
  };

  const handleInputKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter' && inputValue.trim() !== '') {
      const parts = inputValue.split(':');
      if (parts.length === 2) {
        const filterKey = parts[0].trim();
        const values = parts[1].split(',').map((v) => v.trim());

        let updatedOptions = { ...selectedOptions };

        values.forEach((value) => {
          updatedOptions = addTextFilterToSelectedOptions(
            updatedOptions,
            filterKey,
            value,
          );
        });

        onSelectedOptionsChange(updatedOptions);
        setInputValue('');
      } else {
        // TODO(justinsuen): add error handling.
        console.error("Error in format. Please ensure labels are in the format of 'key:value_1, value_2, ... , value_100'")
      }
    }
  };

  const handleRemoveTextFilter = (filterKey: string, textValue: string) => {
    const updatedOptions = removeTextFilterFromSelectedOptions(
      selectedOptions,
      filterKey,
      textValue,
    );
    onSelectedOptionsChange(updatedOptions);
  };

  return (
    <div
      css={{
        display: 'flex',
        gap: 8,
        flexWrap: 'wrap',
        alignItems: 'center',
      }}
    >
      <input
        type="text"
        value={inputValue}
        onChange={handleInputChange}
        onKeyDown={handleInputKeyDown}
        placeholder={placeholder || 'Enter a filter'}
        css={{
          padding: '8px 12px',
          border: '1px solid #ccc',
          borderRadius: 4,
          flexGrow: 1,
          minWidth: 150,
        }}
      />
      {Object.entries(selectedOptions).flatMap(([filterKey, values]) =>
        values.map((textValue, index) => (
          <FilterChip
            key={`${filterKey}-${index}`}
            label={textValue}
            value={textValue}
            categoryValue={filterKey}
            selectedOptions={selectedOptions}
            onSelectedOptionsChange={onSelectedOptionsChange}
            onRemove={() => handleRemoveTextFilter(filterKey, textValue)} // Add onRemove prop
          />
        )),
      )}
    </div>
  );
};
