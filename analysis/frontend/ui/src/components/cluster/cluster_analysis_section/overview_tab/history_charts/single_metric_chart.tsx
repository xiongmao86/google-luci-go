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
  Bar,
  BarChart,
  LabelList,
  Legend,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';

import Grid from '@mui/material/Grid';

import { Metric } from '@/services/metrics';

interface Props {
  chartsCount: number,
  daysCount: number
  color: string,
  isAnnotated: boolean,
  metric: Metric,
  data: any[],
}

export const SingleMetricChart = (
  { chartsCount, daysCount, color, isAnnotated, metric, data }: Props) => {
  // Calculate the chart's column size, given that a chart with data for the
  // maximum of 90 days should use a full row.
  // Note that the Grid container that encapsulates this component must have
  // columns={90}.
  const rows = Math.ceil(chartsCount * daysCount / 90);
  const itemSize = Math.floor((rows * 90) / chartsCount);

  // Reduce chart height if all charts don't fit in 1 row.
  const chartHeight = rows > 1 ? 200 : 400;

  return (
    <Grid item xs={itemSize}
      data-testid={"chart-" + metric.metricId} >
      <ResponsiveContainer
        width="100%"
        height={chartHeight} >
        <BarChart
          data={data}
          syncId="impactMetrics"
          margin={{ top: 20, bottom: 20 }} >
          <XAxis dataKey="date" />
          <YAxis />
          <Legend />
          <Tooltip />
          <Bar
            name={metric.humanReadableName}
            dataKey={`metrics.${metric.metricId}`}
            fill={color}>
            {isAnnotated && (
              <LabelList dataKey={`metrics.${metric.metricId}`} position="top" />
            )}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </Grid>
  );
}
