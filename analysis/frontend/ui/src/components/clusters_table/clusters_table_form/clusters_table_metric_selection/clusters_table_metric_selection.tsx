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

import { useContext } from 'react';
import { useSearchParams } from 'react-router-dom';

import {
  Checkbox,
  FormControl,
  Grid,
  InputLabel,
  ListItemText,
  MenuItem,
  OutlinedInput,
  Select,
  SelectChangeEvent,
} from '@mui/material';

import {
  ClusterTableContextApi,
  ClusterTableContextData,
} from '@/components/clusters_table/clusters_table_context';

const ITEM_HEIGHT = 48;
const ITEM_PADDING_TOP = 8;
const MenuProps = {
  PaperProps: {
    style: {
      maxHeight: ITEM_HEIGHT * 4.5 + ITEM_PADDING_TOP,
      width: 250,
    },
  },
};

const ClustersTableMetricSelection = () => {
  const [searchParams] = useSearchParams({});
  const updateSelectedMetricsParams = useContext(ClusterTableContextApi).updateSelectedMetricsParam;
  const metrics = useContext(ClusterTableContextData).metrics;
  const selectedMetricsParam = searchParams.get('selectedMetrics') || '';

  const selectedMetrics = selectedMetricsParam.split(',');

  function handleSelectedMetricsChanged(event: SelectChangeEvent<typeof selectedMetrics>) {
    const {
      target: { value },
    } = event;
      // On autofill we get a stringified value.
    const selectedMetrics = typeof value === 'string' ? value.split(',') : value;
    updateSelectedMetricsParams(selectedMetrics);
  }

  function renderValue(selected: string[]) {
    return metrics.filter((m) => selected.indexOf(m.metricId) >= 0)
        .map((m) => m.humanReadableName).join(', ');
  }
  return (
    <Grid item>
      <FormControl
        data-testid='metrics-selection'
        sx={{
          width: '100%',
        }}>
        <InputLabel id="metrics-selection-label">Metrics</InputLabel>
        <Select
          labelId="metrics-selection-label"
          id="metrics-selection"
          multiple
          value={selectedMetrics}
          onChange={handleSelectedMetricsChanged}
          input={<OutlinedInput label="Metrics" />}
          renderValue={renderValue}
          MenuProps={MenuProps}
          inputProps={{ 'data-testid': 'clusters-table-metrics-selection' }}
        >
          {metrics.map((metric) => (
            <MenuItem key={metric.metricId} value={metric.metricId}>
              <Checkbox checked={selectedMetrics.indexOf(metric.metricId) > -1} />
              <ListItemText primary={metric.humanReadableName} />
            </MenuItem>
          ))}
        </Select>
      </FormControl>
    </Grid>
  );
};

export default ClustersTableMetricSelection;
