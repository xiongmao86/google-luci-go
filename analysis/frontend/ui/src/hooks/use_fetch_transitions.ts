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

import {
    TransitionPointsRequest,
    getClustersService,
} from '@/services/cluster';
import { prpcRetrier } from '@/services/shared_models';

const useFetchTransitions = (
    project: string,
    algorithm: string,
    id: string,
) => {
    const clustersService = getClustersService();
    return useQuery(['transitions', project, algorithm, id], async () => {
        const request: TransitionPointsRequest = {
            project: project || '',
            clusterAlgorithm: algorithm,
            clusterId: id,
            pValueThreshold: 0.01,
        };

        const response = await clustersService.transitionPoints(request);

        // eslint-disable-next-line @typescript-eslint/no-non-null-assertion
        return response.transitionPoints!;
    }, {
        retry: prpcRetrier,
    });
};

export default useFetchTransitions;
