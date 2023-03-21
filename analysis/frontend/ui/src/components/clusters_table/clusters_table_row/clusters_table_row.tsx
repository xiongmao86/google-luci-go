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

import { useContext } from 'react';
import {
  Link as RouterLink,
  useSearchParams,
} from 'react-router-dom';

import Link from '@mui/material/Link';
import TableCell from '@mui/material/TableCell';
import TableRow from '@mui/material/TableRow';

import { ClusterSummary } from '@/services/cluster';
import { linkToCluster } from '@/tools/urlHandling/links';
import { getMetricColor } from '@/tools/metric_colors';

import { ClusterTableContextData } from '../clusters_table_context';

interface Props {
  project: string,
  cluster: ClusterSummary,
}

interface SparklineProps {
  dailyBreakdown?: string[],
  color: string;
}

const Sparkline = ({ dailyBreakdown, color }: SparklineProps) => {
  if (!dailyBreakdown || dailyBreakdown.length < 2) {
    return null;
  }

  const values = dailyBreakdown.map(v => parseInt(v, 10));
  const max = values.reduce((max, value) => value > max ? value : max, 0) || 1;

  const fullHeight = 30;
  const fullWidth = 100;
  const daySegment = fullWidth / values.length;
  const barWidth = daySegment * 0.7;
  const barOffset = (daySegment - barWidth) / 2;

  let coords: string[] = [];
  values.forEach((value, i) => {
    const x = fullWidth - (i + 0.5) * daySegment;
    const y = fullHeight - fullHeight * value / max;
    coords.push(`${x},${y}`);
  });

  return <svg
    viewBox={`0 0 ${fullWidth} ${fullHeight}`}
    xmlns="http://www.w3.org/2000/svg">
    <line x1={0} y1={fullHeight} x2={fullWidth} y2={fullHeight} stroke={color} />
    {values.map((value, i) => {
      const x = fullWidth - (i + 1) * daySegment + barOffset;
      const height = fullHeight * value / max;
      return <g key={i}>
        <rect
          x={x}
          y={fullHeight - height}
          width={barWidth}
          height={height}
          fill={color}
          fillOpacity="10%" />
      </g>
        ;
    })}
    <polyline
      points={coords.join(' ')}
      fill="none"
      stroke={color} />
  </svg>;
}

const ClustersTableRow = ({
  project,
  cluster,
}: Props) => {
  const [searchParams] = useSearchParams();
  const metrics = useContext(ClusterTableContextData).metrics || [];
  const selectedMetricsParam = searchParams.get('selectedMetrics') || '';

  const selectedMetrics = selectedMetricsParam?.split(',') || [];
  const filteredMetrics = metrics.filter((m) => selectedMetrics.indexOf(m.metricId) > -1);
  return (
    <TableRow>
      <TableCell data-testid="clusters_table_title">
        <Link component={RouterLink} to={linkToCluster(project, cluster.clusterId)} underline="hover">{cluster.title}</Link>
      </TableCell>
      <TableCell data-testid="clusters_table_bug">
        {
          cluster.bug &&
          <Link href={cluster.bug.url} underline="hover">{cluster.bug.linkText}</Link>
        }
      </TableCell>
      {
        filteredMetrics.map((metric) => {
          const clusterMetrics = cluster.metrics || {};
          const metricValue = clusterMetrics[metric.metricId] || { value: '' };
          const metricColor = getMetricColor(metrics.indexOf(metric));
          return (
            <TableCell key={metric.metricId} className="number">
              {metricValue.value || '0'}
              {metricValue.dailyBreakdown && metricValue.dailyBreakdown.length > 1 &&
                <Sparkline
                  dailyBreakdown={metricValue.dailyBreakdown}
                  color={metricColor} />}
            </TableCell>
          );
        })
      }
    </TableRow>
  );
};

export default ClustersTableRow;
