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

import { useQuery } from 'react-query';

import CircularProgress from '@mui/material/CircularProgress';
import Grid from '@mui/material/Grid';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';

import LoadErrorAlert from '@/components/load_error_alert/load_error_alert';
import {
  getClustersService,
  QueryClusterSummariesRequest,
} from '@/services/cluster';

import {
  prpcRetrier,
} from '@/services/shared_models';

import {
  Metric,
} from '@/services/metrics';

import ClustersTableHead, {
  OrderBy,
} from '../clusters_table_head/clusters_table_head';
import ClustersTableRow from '../clusters_table_row/clusters_table_row';

interface Props {
  project: string,
  failureFilter: string,
  orderBy?: OrderBy,
  metrics: Metric[],
  setOrderBy: (orderBy: OrderBy) => void,
}

// orderByClause returns the AIP-132 order by clause needed
// to sort by the given metric.
const orderByClause = (orderBy?: OrderBy): string => {
  if (!orderBy) {
    return '';
  }
  return 'metrics.`' + orderBy.metric + '`.value' + (orderBy.isAscending ? '' : ' desc');
};

// metricsKey returns a unique key to represent the given
// set of metrics.
const metricsKey = (metrics: Metric[]): string => {
  const metricIds = metrics.map((m) => m.metricId);
  // Sort to ensure we treat the input as a set instead
  // of a list.
  metricIds.sort();
  // Metric IDs match the pattern:
  // [a-z][a-z0-9\-]+
  // so it is safe to concatenate them with other characters
  // while still guaranteeing the returned keys is unique
  // for each combination of metrics.
  return metricIds.join(':');
};

const ClustersTableContent = ({
  project,
  failureFilter,
  orderBy,
  metrics,
  setOrderBy,
}: Props) => {
  const clustersService = getClustersService();

  const {
    isLoading,
    isSuccess,
    data: clusters,
    error,
  } = useQuery(
      ['clusters', project, failureFilter, orderByClause(orderBy), metricsKey(metrics)],
      async () => {
        const request : QueryClusterSummariesRequest = {
          project: project,
          failureFilter: failureFilter,
          orderBy: orderByClause(orderBy),
          metrics: metrics.map((m) => m.name),
        };

        return await clustersService.queryClusterSummaries(request);
      }, {
        retry: prpcRetrier,
      },
  );

  const rows = clusters?.clusterSummaries || [];

  return (
    <>
      <Grid item xs={12}>
        <Table size="small" sx={{ overflowWrap: 'anywhere' }}>
          <ClustersTableHead
            setOrderBy={setOrderBy}
            orderBy={orderBy}
            metrics={metrics}/>
          {
            isSuccess && (
              <TableBody data-testid='clusters_table_body'>
                {
                  rows.map((row) => (
                    <ClustersTableRow
                      key={`${row.clusterId.algorithm}:${row.clusterId.id}`}
                      project={project}
                      cluster={row}
                      metrics={metrics}/>
                  ))
                }
              </TableBody>
            )
          }
        </Table>
      </Grid>
      {
        isSuccess && rows.length === 0 && (
          <Grid container item alignItems="center" justifyContent="center">
            Hooray! There are no failures matching the specified criteria.
          </Grid>
        )
      }
      {
        error && (
          <LoadErrorAlert
            entityName="clusters"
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
    </>
  );
};

export default ClustersTableContent;
