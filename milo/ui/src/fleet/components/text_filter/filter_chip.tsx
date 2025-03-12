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

import { Chip } from '@mui/material';

import { SelectedOptions } from '@/fleet/types';

export function FilterChip({
  label,
  value,
  categoryValue,
  selectedOptions,
  onSelectedOptionsChange,
  onRemove,
}: {
  label: string;
  value: string;
  categoryValue: string;
  selectedOptions: SelectedOptions;
  onSelectedOptionsChange: (newSelectedOptions: SelectedOptions) => void;
  onRemove?: () => void;
}) {
  const handleDelete = () => {
    if (onRemove) {
      onRemove();
    } else {
      // Default behavior if onRemove is not provided (for multi-select chips)
      const updatedOptions = {
        ...selectedOptions,
        [categoryValue]: selectedOptions[categoryValue]?.filter(
          (val) => val !== value,
        ),
      };

      if (updatedOptions[categoryValue]?.length === 0) {
        delete updatedOptions[categoryValue];
      }

      onSelectedOptionsChange(updatedOptions);
    }
  };

  return (
    <Chip
      label={`${categoryValue}:${label}`}
      variant="outlined"
      onDelete={handleDelete}
      sx={{
        maxWidth: 300,
        margin: '4px',
      }}
    />
  );
}
