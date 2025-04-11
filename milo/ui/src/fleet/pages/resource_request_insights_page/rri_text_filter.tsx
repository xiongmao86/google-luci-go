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

interface RriTextFilterProps {
  filterName: string;
  currentValue: string;
  setCurrentValue: (value: string) => void;
  triggerApply: (filterName: string) => void;
}

export function RriTextFilter({
  filterName,
  currentValue,
  setCurrentValue,
  triggerApply,
}: RriTextFilterProps) {
  const handleKeyDown = (event: React.KeyboardEvent) => {
    event.stopPropagation();
    if (event.key === 'Enter') {
      triggerApply(filterName);
    }
  };

  return (
    <Box sx={{ padding: 2, display: 'flex', gap: 1, alignItems: 'center' }}>
      <TextField
        label={`Filter by ${filterName}`}
        variant="outlined"
        size="small"
        value={currentValue}
        onChange={(e) => setCurrentValue(e.target.value)}
        onKeyDown={handleKeyDown}
        fullWidth
        sx={{ minWidth: '200px' }}
        autoFocus
      />
    </Box>
  );
}
