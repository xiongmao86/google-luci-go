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
import { AccessTime } from '@mui/icons-material';
import { Box, Button, Menu, MenuItem, Popover } from '@mui/material';
import { DateTimePicker } from '@mui/x-date-pickers/DateTimePicker';
import React, { useState } from 'react';

import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';

import {
  getMenuOption,
  getStartEndTime,
  customizeOptionName,
  menuOption,
  relativeTimeOptions,
  timeRangeSelectorKey,
  endTimeKey,
  startTimeKey,
  optionKey,
} from './time_range_selector_utils';

function searchParamUpdater(key: timeRangeSelectorKey, value: string | null) {
  return (params: URLSearchParams) => {
    const searchParams = new URLSearchParams(params);
    value ? searchParams.set(key, value) : searchParams.delete(key);
    return searchParams;
  };
}

export function TimeRangeSelector() {
  const [searchParams, setURLSearchParams] = useSyncedSearchParams();
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [anchorElPicker, setAnchorElPicker] = useState<null | HTMLElement>(
    null,
  );
  const menuOption = getMenuOption(searchParams);
  const { startTime, endTime } = getStartEndTime(searchParams);

  const handleClick = (event: React.MouseEvent<HTMLButtonElement>) => {
    setAnchorEl(event.currentTarget);
  };

  const handleMenuItemClick = (
    option: menuOption,
    event: React.MouseEvent<HTMLLIElement>,
  ) => {
    // Update search params
    setURLSearchParams(searchParamUpdater(optionKey, option.toString()));
    if (option === customizeOptionName) {
      setAnchorElPicker(event.currentTarget);
      return;
    }
    setURLSearchParams(searchParamUpdater(startTimeKey, null));
    setURLSearchParams(searchParamUpdater(endTimeKey, null));
    // Close the main menu
    setAnchorEl(null);
  };

  const handlePopoverClose = () => {
    setAnchorElPicker(null);
    setAnchorEl(null);
  };

  return (
    <div>
      <Button
        variant="outlined"
        onClick={handleClick}
        sx={{ display: 'flex', gap: '7px' }}
      >
        <AccessTime />
        {menuOption === customizeOptionName ? (
          <>
            {startTime && startTime.toFormat('yyyy-MM-dd HH:mm')} -{' '}
            {endTime && endTime.toFormat('yyyy-MM-dd HH:mm')}
          </>
        ) : (
          menuOption
        )}
      </Button>
      <Menu
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={() => setAnchorEl(null)}
      >
        {[...Object.keys(relativeTimeOptions), customizeOptionName].map(
          (option) => (
            <MenuItem
              key={option}
              onClick={(e) => handleMenuItemClick(option, e)}
            >
              {option}
            </MenuItem>
          ),
        )}
      </Menu>
      <Popover
        open={Boolean(anchorElPicker)}
        anchorEl={anchorElPicker}
        onClose={handlePopoverClose}
        anchorOrigin={{
          vertical: 'top',
          horizontal: 'right',
        }}
        transformOrigin={{
          vertical: 'top',
          horizontal: 'left',
        }}
      >
        <Box
          sx={{
            padding: '5px',
          }}
        >
          <Box sx={{ margin: '12px' }}>
            <DateTimePicker
              label="Start Time"
              value={startTime}
              onChange={(newValue) =>
                newValue &&
                setURLSearchParams(
                  searchParamUpdater(
                    startTimeKey,
                    newValue.startOf('minute').toUTC().toISO(),
                  ),
                )
              }
            />
          </Box>
          <Box sx={{ margin: '12px' }}>
            <DateTimePicker
              label="End Time"
              value={endTime}
              onChange={(newValue) =>
                newValue &&
                setURLSearchParams(
                  searchParamUpdater(
                    endTimeKey,
                    newValue.startOf('minute').toUTC().toISO(),
                  ),
                )
              }
            />
          </Box>
        </Box>
      </Popover>
    </div>
  );
}
