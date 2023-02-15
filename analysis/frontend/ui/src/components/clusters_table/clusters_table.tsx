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


import CircularProgress from '@mui/material/CircularProgress';
import Grid from '@mui/material/Grid';

import { useEffect, useMemo } from 'react';
import { ParamKeyValuePair, useSearchParams } from 'react-router-dom';
import LoadErrorAlert from '@/components/load_error_alert/load_error_alert';
import useFetchMetrics from '@/hooks/use_fetch_metrics';

import { Metric } from '@/services/metrics';
import ClustersTableContent from './clusters_table_content/clusters_table_content';
import ClustersTableForm from './clusters_table_form/clusters_table_form';
import { ClusterTableConstextWrapper } from './clusters_table_context';
import { OrderBy } from './clusters_table_head/clusters_table_head';

interface Props {
    project: string;
}

const ClustersTable = ({
  project,
}: Props) => {
  const [searchParams, setSearchParams] = useSearchParams();

  const {
    isLoading,
    isSuccess,
    data: metrics,
    error,
  } = useFetchMetrics();

  const defaultOrderBy: OrderBy | undefined = useMemo(() => {
    let maxSortPriorityMetric: Metric | undefined;
    let val: OrderBy | undefined;
    if (metrics === undefined) {
      return undefined;
    }
    metrics.forEach((metric) => {
      if (maxSortPriorityMetric === undefined || metric.sortPriority > maxSortPriorityMetric.sortPriority) {
        maxSortPriorityMetric = metric;
      }
    });
    if (maxSortPriorityMetric) {
      val = {
        metric: maxSortPriorityMetric.metricId,
        isAscending: false,
      };
    }
    return val;
  }, [metrics]);

  // Set the default order by and the selected metrics
  // if there are none in the URL already.
  useEffect(() => {
    const orderBy = searchParams.get('orderBy');
    const params : ParamKeyValuePair[] = [];
    if (!orderBy && defaultOrderBy !== undefined) {
      params.push(['orderBy', defaultOrderBy.metric]);
    }
    const selectedMetricsParam = searchParams.get('selectedMetrics');
    if (!selectedMetricsParam && metrics) {
      const selectedMetricsIds = metrics?.filter((m) => m.isDefault).map((m) => m.metricId);
      params.push(['selectedMetrics', selectedMetricsIds.join(',')]);
    }
    for (const [k, v] of searchParams.entries()) {
      if (!params.find((item) => item[0] === k)) {
        params.push([k, v]);
      }
    }
    if (params.length > 0) {
      setSearchParams(params);
    }
  }, [searchParams, setSearchParams, defaultOrderBy, metrics]);


  return (
    <ClusterTableConstextWrapper metrics={metrics}>
      <Grid container columnGap={2} rowGap={2}>
        <ClustersTableForm />
        {
          error && (
            <LoadErrorAlert
              entityName="metrics"
              error={error}
            />
          )
        }
        {
          isLoading && (
            <Grid container item alignItems="center" justifyContent="center">
              <CircularProgress />
            </Grid>
          )
        }
        {
          isSuccess && metrics !== undefined && (
            <ClustersTableContent
              project={project}
            />
          )
        }
      </Grid>
    </ClusterTableConstextWrapper>
  );
};

export default ClustersTable;
