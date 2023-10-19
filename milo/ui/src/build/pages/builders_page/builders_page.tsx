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

import { Input, LinearProgress } from '@mui/material';
import { Fragment, useEffect } from 'react';
import { useParams } from 'react-router-dom';

import { formatBuilderId } from '@/build/tools/utils';
import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { PageMeta } from '@/common/components/page_meta';
import { UiPage } from '@/common/constants';
import { useInfinitePrpcQuery } from '@/common/hooks/prpc_query_v2/use_infinite_prpc_query';
import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';
import {
  ListBuildersRequest,
  MiloInternalClientImpl,
} from '@/proto/go.chromium.org/luci/milo/proto/v1/rpc';

import { BuilderGroupIdBar } from './builder_group_id_bar';
import { BuilderRow } from './builder_row';

const DEFAULT_NUM_OF_BUILDS = 25;

function getNumOfBuilds(params: URLSearchParams) {
  return Number(params.get('numOfBuilds')) || DEFAULT_NUM_OF_BUILDS;
}

function numOfBuildsUpdater(newNumOfBuilds: number) {
  return (params: URLSearchParams) => {
    const searchParams = new URLSearchParams(params);
    if (newNumOfBuilds === DEFAULT_NUM_OF_BUILDS) {
      searchParams.delete('numOfBuilds');
    } else {
      searchParams.set('numOfBuilds', String(newNumOfBuilds));
    }
    return searchParams;
  };
}

export function BuildersPage() {
  const { project, group = '' } = useParams();

  if (!project) {
    throw new Error('invariant violated: project should be set');
  }

  const [searchParams, setSearchparams] = useSyncedSearchParams();
  const numOfBuilds = getNumOfBuilds(searchParams);

  const { data, isLoading, error, isError, fetchNextPage, hasNextPage } =
    useInfinitePrpcQuery({
      host: '',
      insecure: location.protocol === 'http:',
      ClientImpl: MiloInternalClientImpl,
      method: 'ListBuilders',
      request: ListBuildersRequest.fromPartial({
        project,
        group,
        pageSize: 100,
      }),
    });

  if (isError) {
    throw error;
  }

  useEffect(() => {
    if (isLoading || !hasNextPage) {
      return;
    }
    fetchNextPage();
  }, [isLoading, hasNextPage, data?.pages.length, fetchNextPage]);

  const builderCount =
    data?.pages.reduce((prev, p) => prev + p.builders.length, 0) || 0;

  return (
    <>
      <PageMeta
        project={project}
        selectedPage={UiPage.Builders}
        title={`${group || project} | Builders`}
      />
      <BuilderGroupIdBar project={project} group={group} />
      <LinearProgress
        value={100}
        variant={isLoading ? 'indeterminate' : 'determinate'}
        color="primary"
      />
      <div
        css={{
          marginTop: '5px',
          marginLeft: '10px',
        }}
      >
        <table css={{ width: '100%' }}>
          <tbody
            css={{
              '& > tr:nth-of-type(2n+1)': {
                background: 'var(--block-background-color)',
              },
            }}
          >
            {data?.pages.map((p, i) => (
              <Fragment key={i}>
                {p.builders?.map((b) => (
                  <BuilderRow
                    key={formatBuilderId(b.id!)}
                    builder={b.id!}
                    numOfBuilds={numOfBuilds}
                  />
                ))}
              </Fragment>
            ))}
          </tbody>
        </table>

        <div id="loading-row">
          <span>Showing {builderCount} builders.</span>
          <br />
          <span>
            Number of builds per builder (10-100):
            <Input
              id="num-of-builds"
              type="number"
              value={numOfBuilds}
              onChange={(e) => {
                setSearchparams(numOfBuildsUpdater(Number(e.target.value)));
              }}
            />
          </span>
        </div>
      </div>
    </>
  );
}

export const element = (
  // See the documentation for `<LoginPage />` for why we handle error this way.
  <RecoverableErrorBoundary key="builders">
    <BuildersPage />
  </RecoverableErrorBoundary>
);
