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

import dayjs from 'dayjs';
import { useContext } from 'react';

import CircularProgress from '@mui/material/CircularProgress';
import Grid from '@mui/material/Grid';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';

import LoadErrorAlert from '@/components/load_error_alert/load_error_alert';
import {
  ClustersFetchOptions,
  useFetchClusterMetricBreakdowns,
  useFetchClusterSummaries,
} from '@/hooks/use_fetch_clusters';
import { clusterIDAsKey } from '@/services/shared_models';

import { ClusterTableContextData } from '../clusters_table_context';
import { TIME_INTERVAL_OPTIONS } from '../clusters_table_form/clusters_table_interval_selection/clusters_table_interval_selection';
import ClustersTableHead from '../clusters_table_head/clusters_table_head';
import ClustersTableRow from '../clusters_table_row/clusters_table_row';
import {
  useFilterParam as useFailureFilterParam,
  useIntervalParam,
  useOrderByParam,
  useSelectedMetricsParam,
} from '../hooks';

interface Props {
  project: string,
}

const ClustersTableContent = ({
  project,
}: Props) => {
  const metrics = useContext(ClusterTableContextData).metrics;

  const [failureFilter] = useFailureFilterParam();
  const [interval] = useIntervalParam(TIME_INTERVAL_OPTIONS);
  const [orderBy] = useOrderByParam(metrics);
  const [selectedMetrics] = useSelectedMetricsParam(metrics);

  const fetchMetrics = metrics.filter((m) => selectedMetrics.indexOf(m) > -1);

  const fetchOptions: ClustersFetchOptions = {
    project: project,
    failureFilter: failureFilter,
    orderBy: orderBy,
    metrics: fetchMetrics,
    interval: interval,
    latestTime: dayjs(),
  };
  const {
    isLoading: isSummariesLoading,
    isSuccess: isSummariesSuccess,
    data: summaries,
    error: summariesError
  } = useFetchClusterSummaries(fetchOptions);
  const {
    isLoading: isBreakdownsLoading,
    isSuccess: isBreakdownsSuccess,
    data: breakdowns,
  } = useFetchClusterMetricBreakdowns(fetchOptions);

  const rows = summaries?.clusterSummaries || [];
  const rowBreakdowns = breakdowns || {};

  if (isSummariesLoading && !isSummariesSuccess) {
    return (
      <Grid container item alignItems="center" justifyContent="center">
        <CircularProgress />
      </Grid>
    );
  }

  if (summariesError) {
    return (
      <LoadErrorAlert
        entityName="clusters"
        error={summariesError}
      />
    );
  }

  return (
    <>
      <Grid item xs={12}>
        <Table size="small" sx={{ overflowWrap: 'anywhere' }}>
          <ClustersTableHead />
          {
            isSummariesSuccess && (
              <TableBody data-testid='clusters_table_body'>
                {
                  rows.map((row) => {
                    const clusterKey = clusterIDAsKey(row.clusterId);
                    return <ClustersTableRow
                      key={clusterKey}
                      project={project}
                      cluster={row}
                      isBreakdownLoading={isBreakdownsLoading}
                      isBreakdownSuccess={isBreakdownsSuccess}
                      metricBreakdown={rowBreakdowns[clusterKey]}
                    />;
                  })
                }
              </TableBody>
            )
          }
        </Table>
        {isSummariesSuccess && rows.length === 0 && (
          <Grid container item alignItems="center" justifyContent="center">
            Hooray! There are no failures matching the specified criteria.
          </Grid>
        )}
      </Grid>
    </>
  );
};

export default ClustersTableContent;
