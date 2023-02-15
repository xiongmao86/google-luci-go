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

import { createContext } from 'react';
import { useSearchParams, ParamKeyValuePair } from 'react-router-dom';

import { Metric } from '@/services/metrics';
import { OrderBy } from './clusters_table_head/clusters_table_head';

interface ClusterTableData {
  metrics: Metric[];
}

interface ClusterTableApi {
  updateFailureFilterParam: (failureFilter: string) => void;
  updateOrderByParams: (orderBy: OrderBy) => void;
  updateSelectedMetricsParam: (selectedMetrics: string[]) => void;
}

export const ClusterTableContextData = createContext<ClusterTableData>({
  metrics: [],
});

export const ClusterTableContextApi = createContext<ClusterTableApi>({
  // eslint-disable-next-line @typescript-eslint/no-empty-function, @typescript-eslint/no-unused-vars
  updateFailureFilterParam: (_failureFilter: string) => {},
  // eslint-disable-next-line @typescript-eslint/no-empty-function, @typescript-eslint/no-unused-vars
  updateOrderByParams: ( _orderBy: OrderBy) => {},
  // eslint-disable-next-line @typescript-eslint/no-empty-function, @typescript-eslint/no-unused-vars
  updateSelectedMetricsParam: (_selectedMetrics: string[]) => {},
});

interface Props {
  metrics: Metric[] | undefined;
  children: React.ReactNode;
}

export const ClusterTableConstextWrapper = ({ metrics, children }: Props) => {
  const [searchParams, setSearchParams] = useSearchParams();

  const updateFailureFilterParam = (failureFilter: string) => {
    const params : ParamKeyValuePair[] = [];

    for (const [k, v] of searchParams.entries()) {
      if (k !== 'q') {
        params.push([k, v]);
      }
    }

    if (failureFilter !== '') {
      params.push(['q', failureFilter]);
    }
    setSearchParams(params);
  };

  const updateOrderByParams = (orderBy: OrderBy) => {
    const params : ParamKeyValuePair[] = [];

    for (const [k, v] of searchParams.entries()) {
      if (k !== 'orderBy' && k !== 'orderDir') {
        params.push([k, v]);
      }
    }
    if (orderBy) {
      params.push(['orderBy', orderBy.metric]);
      if (orderBy.isAscending) {
        params.push(['orderDir', 'asc']);
      }
    }
    setSearchParams(params);
  };

  const updateSelectedMetricsParam = (selectedMetrics: string[]) => {
    const params : ParamKeyValuePair[] = [];

    for (const [k, v] of searchParams.entries()) {
      if (k !== 'selectedMetrics') {
        params.push([k, v]);
      }
    }
    params.push(['selectedMetrics', selectedMetrics.join(',')]);
    setSearchParams(params);
  };


  return (
    <ClusterTableContextApi.Provider value={{
      updateFailureFilterParam,
      updateOrderByParams,
      updateSelectedMetricsParam,
    }}>
      <ClusterTableContextData.Provider value={{
        metrics: metrics || [],
      }}>
        {children}
      </ClusterTableContextData.Provider>
    </ClusterTableContextApi.Provider>
  );
};
