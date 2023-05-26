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

import Box from '@mui/material/Box';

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
  // Calculate the relative minimum width of the chart based on the
  // number of days (90 days is the max).
  const chartMinWidth = (daysCount / 90) * 100;

  // Reduce chart height if all charts don't fit in 1 row.
  const chartHeight = chartMinWidth * chartsCount > 100 ? 200 : 400;

  return (
    <Box
      data-testid={"chart-" + metric.metricId}
      sx={{
        flex: "1 1 30%",
        minWidth: `${chartMinWidth}%`
      }} >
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
    </Box>
  );
}
