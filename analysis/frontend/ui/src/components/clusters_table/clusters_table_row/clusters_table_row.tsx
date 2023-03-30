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
import { getMetricColor } from '@/tools/metric_colors';
import { linkToCluster } from '@/tools/urlHandling/links';

import { ClusterTableContextData } from '../clusters_table_context';

// The dimensions of the sparkline element, in pixels.
const SPARKLINE_WIDTH = 100;
const SPARKLINE_HEIGHT = 30;

interface Props {
  project: string,
  cluster: ClusterSummary,
  isBreakdownLoading?: boolean,
  isBreakdownSuccess?: boolean,
}

interface PlaceholderSparkline {
  placeholder: string;
  color: string;
}

interface SparklineProps {
  values: string[],
  color: string;
}

const PlaceholderSparkline = ({ placeholder, color }: PlaceholderSparkline) => {
  return <svg
    data-testid='clusters_table_placeholder_sparkline'
    viewBox={`0 0 ${SPARKLINE_WIDTH} ${SPARKLINE_HEIGHT}`}
    xmlns="http://www.w3.org/2000/svg">
    <text y={SPARKLINE_HEIGHT} fill={color}>
      {placeholder}
    </text>
  </svg>;
}

const Sparkline = ({ values, color }: SparklineProps) => {
  if (!values || values.length < 2) {
    return null;
  }

  const parsedValues = values.map(v => parseInt(v, 10));
  const max = parsedValues.reduce((max, value) => value > max ? value : max, 0) || 1;

  const daySegment = SPARKLINE_WIDTH / values.length;
  const barWidth = daySegment * 0.7;
  const barOffset = (daySegment - barWidth) / 2;

  let coords: string[] = [];
  parsedValues.forEach((value, i) => {
    const x = SPARKLINE_WIDTH - (i + 0.5) * daySegment;
    const y = SPARKLINE_HEIGHT - SPARKLINE_HEIGHT * value / max;
    coords.push(`${x},${y}`);
  });

  return <svg
    data-testid='clusters_table_sparkline'
    viewBox={`0 0 ${SPARKLINE_WIDTH} ${SPARKLINE_HEIGHT}`}
    xmlns="http://www.w3.org/2000/svg">
    <line x1={0} y1={SPARKLINE_HEIGHT} x2={SPARKLINE_WIDTH} y2={SPARKLINE_HEIGHT} stroke={color} />
    {parsedValues.map((value, i) => {
      const x = SPARKLINE_WIDTH - (i + 1) * daySegment + barOffset;
      const height = SPARKLINE_HEIGHT * value / max;
      return <g key={i}>
        <rect
          x={x}
          y={SPARKLINE_HEIGHT - height}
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
};

const ClustersTableRow = ({
  project,
  cluster,
  isBreakdownLoading,
  isBreakdownSuccess,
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
          const metricValue = clusterMetrics[metric.metricId] || { value: '', dailyBreakdown: [] };

          const metricColor = getMetricColor(metrics.indexOf(metric));
          const dailyBreakdown = metricValue.dailyBreakdown || [];
          return (
            <TableCell key={metric.metricId} className="number">
              {metricValue.value || '0'}
              {isBreakdownLoading && !isBreakdownSuccess &&
                <PlaceholderSparkline placeholder='...' color={metricColor} />
              }
              {isBreakdownSuccess && dailyBreakdown && dailyBreakdown.length > 1 &&
                <Sparkline values={dailyBreakdown} color={metricColor} />
              }
            </TableCell>
          );
        })
      }
    </TableRow>
  );
};

export default ClustersTableRow;
