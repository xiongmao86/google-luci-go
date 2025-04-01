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

import { Autocomplete, TextField } from '@mui/material';
import { useMemo, useState } from 'react';

import { OptionCategory, SelectedOptions } from '@/fleet/types';

export const DeviceListSearchBar = ({
  options,
  onSelectedOptionsChange,
  isLoading,
}: {
  options: OptionCategory[];
  onSelectedOptionsChange: (newSelectedOptions: SelectedOptions) => void;
  isLoading?: boolean;
}) => {
  const [deviceID, setDeviceID] = useState<string>('');
  const deviceList = useMemo(() => {
    const deviceOptions = options.filter((value) => value.value == 'id');
    if (deviceOptions.length === 0) {
      return [];
    }
    return deviceOptions[0].options.map((value) => value.value);
  }, [options]);

  return (
    <Autocomplete
      value={deviceID}
      sx={{ width: '300px' }}
      size="small"
      clearOnEscape
      clearOnBlur
      selectOnFocus
      handleHomeEndKeys
      loading={isLoading}
      options={deviceList}
      autoHighlight
      noOptionsText="No devices found"
      onChange={(_, newDeviceID) => {
        if (newDeviceID !== null) {
          onSelectedOptionsChange({ id: [newDeviceID] });
          // Clear input
          setDeviceID('');
        }
      }}
      renderInput={(params) => (
        <TextField {...params} label="Search devices by ID" />
      )}
    />
  );
};
