// Copyright 2023 The LUCI Authors.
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

import {
  FormControl,
  Grid,
  InputLabel,
  MenuItem,
  OutlinedInput,
  Select,
  SelectChangeEvent,
} from '@mui/material';

import {
  useIntervalParam,
  TimeInterval,
} from '@/components/clusters_table/hooks';

const ITEM_HEIGHT = 48;
const ITEM_PADDING_TOP = 8;
const MenuProps = {
  PaperProps: {
    style: {
      maxHeight: ITEM_HEIGHT * 4.5 + ITEM_PADDING_TOP,
      width: 100,
    },
  },
};

export const TimeIntervalOptions: TimeInterval[] = [
  {
    id: '1d',
    label: '1 day',
    duration: 24,
  },
  {
    id: '3d',
    label: '3 days',
    duration: 3*24,
  },
  {
    id: '1w',
    label: '1 week',
    duration: 7*24,
  },
];

const ClustersTableIntervalSelection = () => {
  const [selectedInterval, updateIntervalParam] = useIntervalParam(TimeIntervalOptions);

  function handleTimePeriodChanged(event: SelectChangeEvent) {
    const {
      target: { value },
    } = event;
    const newInterval = TimeIntervalOptions.find((interval) => interval.id === value) || TimeIntervalOptions[0];
    updateIntervalParam(newInterval);
  }

  return (
    <Grid item>
      <FormControl
        data-testid='interval-selection'
        sx={{
          width: '100%',
        }}>
        <InputLabel id="interval-selection-label">Date range</InputLabel>
        <Select
          labelId="interval-selection-label"
          id="interval-selection"
          value={selectedInterval.id}
          onChange={handleTimePeriodChanged}
          input={<OutlinedInput label="Date range" />}
          MenuProps={MenuProps}
          inputProps={{ 'data-testid': 'clusters-table-interval-selection' }}
        >
          {TimeIntervalOptions.map((interval) => (
            <MenuItem key={interval.id} value={interval.id}>
              {interval.label}
            </MenuItem>
          ))}
        </Select>
      </FormControl>
    </Grid>
  );
};

export default ClustersTableIntervalSelection;
