// Copyright 2022 The LUCI Authors.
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

import { useContext, useState } from 'react';
import {
  Link as RouterLink,
} from 'react-router-dom';

import CircularProgress from '@mui/material/CircularProgress';
import Grid from '@mui/material/Grid';
import Link from '@mui/material/Link';
import TabPanel from '@mui/lab/TabPanel';
import Typography from '@mui/material/Typography';
import PanelHeading from '@/components/headings/panel_heading/panel_heading';

import LoadErrorAlert from '@/components/load_error_alert/load_error_alert';
// import ImpactTable from '@/components/cluster/cluster_analysis_section/overview_tab/impact_table/impact_table';
// import useFetchCluster from '@/hooks/use_fetch_cluster';
import { ClusterContext } from '../../cluster_context';
import { ClusterHistoryRequest, getClustersService } from '@/services/cluster';
import { useQuery } from 'react-query';
import { prpcRetrier } from '@/services/shared_models';
import { XAxis, YAxis, Tooltip, Legend, BarChart, Bar, ResponsiveContainer } from 'recharts';
import { FormControl, InputLabel, MenuItem, OutlinedInput, Select, SelectChangeEvent } from '@mui/material';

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

interface Props {
  // The name of the tab.
  value: string;
}

const metricColors = {
  presubmitRejects: "#6c40bf",
  criticalFailuresExonerated: "#0084ff",
  failures: "#d23a2d",
}
const metrics = ['presubmitRejects', 'criticalFailuresExonerated', 'failures'];
const OverviewTab = ({
  value,
}: Props) => {
  const clusterId = useContext(ClusterContext);
  const [days, setDays] = useState(7);
  const [selectedMetrics, setSelectedMetrics] = useState([...metrics]);

  const clustersService = getClustersService();
  const {
    isLoading,
    isSuccess,
    data,
    error,
  } = useQuery(['cluster', clusterId.project, clusterId.algorithm, clusterId.id, 'history', days], async () => {
    const request: ClusterHistoryRequest = {
      parent: `projects/${encodeURIComponent(clusterId.project || '')}/clusters/${encodeURIComponent(clusterId.algorithm || '')}/${encodeURIComponent(clusterId.id || '')}/history`,
      days: days,
    };

    const response = await clustersService.clusterHistory(request);

    // eslint-disable-next-line @typescript-eslint/no-non-null-assertion
    return response;
  }, {
    retry: prpcRetrier,
  });
  //useFetchCluster(clusterId.project, clusterId.algorithm, clusterId.id);

  const handleMetricChange = (event: SelectChangeEvent<typeof selectedMetrics>) => {
    const {
      target: { value },
    } = event;
    setSelectedMetrics(
      // On autofill we get a stringified value.
      typeof value === 'string' ? value.split(',') : value,
    );
  };

  return (
    <TabPanel value={value}>
      <div style={{ display: 'flex', alignItems: 'baseline', gap: '1rem'}}>
        <PanelHeading>History</PanelHeading>
        <Typography color="GrayText">All dates and times are in UTC.</Typography>
        <div style={{flexGrow: 1}}></div>
        <FormControl sx={{ m: 1, width: 300 }}>
          <InputLabel id="date-range-label">Date Range</InputLabel>
          <Select
            labelId="date-range-label"
            value={days}
            label="Date Range"
            onChange={e => setDays(e.target.value as number)}
          >
            <MenuItem value={7}>7 days</MenuItem>
            <MenuItem value={30}>30 days</MenuItem>
            <MenuItem value={90}>90 days</MenuItem>
          </Select>
        </FormControl>
        <FormControl sx={{ m: 1, width: 300 }}>
          <InputLabel id="metric-label">Metrics</InputLabel>
          <Select
            labelId="metric-label"
            multiple
            value={selectedMetrics}
            onChange={handleMetricChange}
            input={<OutlinedInput label="Name" />}
            MenuProps={MenuProps}
          >
            {metrics.map(m => {
              return <MenuItem
                key={m}
                value={m}
                style={{ fontWeight: selectedMetrics.indexOf(m) == -1 ? 'normal' : 'bold' }}
              >
                {m}
              </MenuItem>
            })}
          </Select>
        </FormControl>
      </div>
      {
        isLoading && (
          <Grid container item alignItems="center" justifyContent="center">
            <CircularProgress />
          </Grid>
        )
      }
      {
        error && (
          <LoadErrorAlert
            entityName="cluster impact"
            error={error}
          />
        )
      }
      {
        isSuccess && data && (
          <ResponsiveContainer width="100%" height={400}>
            <BarChart data={data.days} margin={{ top: 20, bottom: 20 }}>
              <XAxis dataKey="date" />
              <YAxis />
              <Legend />
              <Tooltip />
              {selectedMetrics.map(m => {
                const mk = m as keyof (typeof metricColors);
                return <Bar dataKey={m} fill={metricColors[mk]} />;
              })}
            </BarChart>
          </ResponsiveContainer>
        )
      }
      <Typography paddingTop='2rem'>To see examples of failures in this cluster, view <Link component={RouterLink} to='#recent-failures'>Recent Failures</Link>.</Typography>
    </TabPanel>
  );
};

export default OverviewTab;
