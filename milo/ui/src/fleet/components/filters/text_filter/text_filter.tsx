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

import { TextField } from '@mui/material';
import { useState, useEffect } from 'react';

import { FilterChip } from '@/fleet/components/filters/filter_chip';

export const TextFilter = ({
  filterKey,
  value,
  onValueChange,
  placeholder,
}: {
  filterKey: string;
  value: string[];
  onValueChange: (newValue: string[]) => void;
  placeholder?: string;
}) => {
  const [inputValue, setInputValue] = useState('');

  useEffect(() => {
    setInputValue(value.join(', '));
  }, [value]);

  useEffect(() => {
    setInputValue('');
  }, [filterKey]);

  const handleInputChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    setInputValue(event.target.value);
  };

  const handleInputKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter' && inputValue.trim() !== '') {
      const values = inputValue.split(',').map((v) => v.trim());
      const uniqueNewValues = values.filter(
        (newValue) => !value.includes(newValue),
      );

      if (uniqueNewValues.length !== values.length) {
        // Duplicate values were detected
        const duplicateValues = values.filter((newValue) =>
          value.includes(newValue),
        );
        console.warn(
          `Duplicate filter values detected for ${filterKey}: ${duplicateValues.join(', ')}`,
        );
      }

      onValueChange([...value, ...uniqueNewValues]);
      // Use a slight delay to ensure the input field clears correctly
      setTimeout(() => {
        setInputValue('');
      }, 0);
    }
  };

  const handleRemoveTextFilter = (textValue: string) => {
    const updatedValues = value.filter((val) => val !== textValue);
    onValueChange(updatedValues);
  };

  return (
    <div
      css={{
        display: 'flex',
        gap: 8,
        flexWrap: 'wrap',
        alignItems: 'center',
        marginTop: '8px',
      }}
    >
      <TextField
        type="text"
        label={filterKey}
        value={inputValue}
        onChange={handleInputChange}
        onKeyDown={handleInputKeyDown}
        placeholder={placeholder || 'Enter comma-separated filter values.'}
        variant="outlined"
        size="small"
        sx={{
          flexGrow: 0,
          minWidth: 150,
        }}
      />
      {value.map((textValue, index) => (
        <FilterChip
          key={`${filterKey}-${index}`}
          filterValue={textValue}
          categoryLabel={filterKey}
          onRemove={() => handleRemoveTextFilter(textValue)}
        />
      ))}
    </div>
  );
};
