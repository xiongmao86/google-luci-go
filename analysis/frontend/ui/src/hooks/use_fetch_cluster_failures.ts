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

import { useQuery, UseQueryResult } from 'react-query';

import {
  getClustersService,
  DistinctClusterFailure,
} from '@/services/cluster';
import { prpcRetrier } from '@/services/shared_models';
import { Metric } from '@/services/metrics';

const useFetchClusterFailures = (
    project: string,
    algorithm: string,
    id: string,
    filterToMetric: Metric | undefined,
): UseQueryResult<DistinctClusterFailure[], Error> => {
  return useQuery(['clusterFailures', project, algorithm, id, filterToMetric?.metricId],
    async () => {
      const service = getClustersService();

      let filterToMetricNames: string[] | undefined;
      if (filterToMetric) {
        filterToMetricNames = [filterToMetric.name];
      }

      const response = await service.queryClusterFailures({
        parent: `projects/${project}/clusters/${algorithm}/${id}/failures`,
        filterMetrics: filterToMetricNames,
      });
      return response.failures || [];
    }, {
      retry: prpcRetrier,
    });
};

export default useFetchClusterFailures;
