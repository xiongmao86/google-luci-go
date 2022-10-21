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

import {
  useEffect,
  useState,
} from 'react';
import { useQuery } from 'react-query';

import CircularProgress from '@mui/material/CircularProgress';
import Grid from '@mui/material/Grid';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';

import LoadErrorAlert from '@/components/load_error_alert/load_error_alert';
import {
  getClustersService,
} from '@/services/cluster';
import {
  getTestVariantsService,
  QueryTestVariantFailureRateRequest,
} from '@/services/test_variants';
import { prpcRetrier } from '@/services/shared_models';

import {
  MetricName,
  TestVariantDetails,
  testVariantsByExonerations,
  testVariantFromAnalysis,
} from '@/components/test_variants_table/model';

import TestVariantsTableRow from './test_variants_table_row/test_variants_table_row';
import TestVariantsTableHead from './test_variants_table_head/test_variants_table_head';

interface Props {
  project: string;
  clusterAlgorithm: string;
  clusterId: string;
}

const TestVariantsTable = ({
  project,
  clusterAlgorithm,
  clusterId,
}: Props) => {
  const [testVariants, setTestVariants] = useState<TestVariantDetails[]>([]);

  const [sortMetric, setCurrentSortMetric] = useState<MetricName>('beingExonerated');
  const [isAscending, setIsAscending] = useState(false);

  const {
    isLoading,
    data: unsortedTestVariants,
    error,
  } = useQuery(
      ['testVariants', project, clusterAlgorithm, clusterId],
      async () => {
        const service = getClustersService();
        const failureResponse = await service.queryClusterFailures({
          parent: `projects/${project}/clusters/${clusterAlgorithm}/${clusterId}/failures`,
        });
        let tvs = testVariantsByExonerations(failureResponse);
        if (tvs.length > 100) {
          tvs = tvs.slice(0, 100);
        }
        const tvRequest: QueryTestVariantFailureRateRequest = {
          project: project,
          testVariants: tvs.map((v) => {
            return {
              testId: v.testId,
              variant: v.variant,
            };
          }),
        };
        const tvService = getTestVariantsService();
        const tvResponse = await tvService.queryFailureRate(tvRequest);
        return tvResponse.testVariants?.map((tv) => testVariantFromAnalysis(tv)) || [];
      }, {
        retry: prpcRetrier,
      });

  useEffect(() => {
    if (unsortedTestVariants) {
      setTestVariants(unsortedTestVariants);
    }
  }, [unsortedTestVariants, sortMetric, isAscending]);

  const toggleSort = (metric: MetricName) => {
    if (metric === sortMetric) {
      setIsAscending(!isAscending);
    } else {
      setCurrentSortMetric(metric);
      setIsAscending(false);
    }
  };

  if (error) {
    return (
      <LoadErrorAlert
        entityName="test variants"
        error={error}
      />
    );
  }

  if (isLoading) {
    return (
      <Grid container item alignItems="center" justifyContent="center">
        <CircularProgress />
      </Grid>
    );
  }

  return (
    <Grid container columnGap={2} rowGap={2}>
      <Grid item xs={12}>
        <Table size="small">
          <TestVariantsTableHead
            toggleSort={toggleSort}
            sortMetric={sortMetric}
            isAscending={isAscending}/>
          <TableBody>
            {
              testVariants.map((tv) => (
                <TestVariantsTableRow
                  project={project}
                  testVariant={tv}
                  key={tv.key}/>
              ))
            }
          </TableBody>
        </Table>
      </Grid>
    </Grid>
  );
};

export default TestVariantsTable;
