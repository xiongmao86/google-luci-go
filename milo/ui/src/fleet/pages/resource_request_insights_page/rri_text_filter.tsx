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

import { Box, TextField } from '@mui/material';
import React, { useEffect, useState } from 'react';

interface RriTextFilterProps {
  handleTextFilterChange: (filterName: string, value: string) => void;
}

export function RriTextFilter({ handleTextFilterChange }: RriTextFilterProps) {
  // Get the current filter value from the parent scope (closure)
  const currentValue = '';
  // Local state to hold the input value before applying
  const [inputValue, setInputValue] = useState(currentValue);

  // Effect to update local state if the prop changes (e.g., URL updated elsewhere)
  useEffect(() => {
    setInputValue(currentValue);
  }, [currentValue]);

  const handleApply = () => {
    handleTextFilterChange('rr_id', inputValue.trim());
  };

  // Optional: Handle Enter key press in the text field to apply
  const handleKeyDown = (event: React.KeyboardEvent) => {
    event.stopPropagation();
    if (event.key === 'Enter') {
      handleApply();
    }
  };

  return (
    <Box sx={{ padding: 2, display: 'flex', gap: 1, alignItems: 'center' }}>
      <TextField
        label="Filter by RR ID"
        variant="outlined"
        size="small"
        value={inputValue}
        onChange={(e) => setInputValue(e.target.value)}
        onKeyDown={handleKeyDown}
        fullWidth
        sx={{ minWidth: '200px' }}
      />
    </Box>
  );
}
