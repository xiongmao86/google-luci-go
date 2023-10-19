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

import styled from '@emotion/styled';
import { CircularProgress, Link } from '@mui/material';

import { usePrpcQuery } from '@/common/hooks/prpc_query_v2';
import { getBuilderURLPath } from '@/common/tools/url_utils';
import { BuilderID } from '@/proto/go.chromium.org/luci/buildbucket/proto/builder_common';
import {
  MiloInternalClientImpl,
  QueryBuilderStatsRequest,
} from '@/proto/go.chromium.org/luci/milo/proto/v1/rpc';

const Container = styled.div({
  display: 'grid',
  gridTemplateColumns: 'auto auto',
  height: '20px',
  gap: '5px',
  '& > .stats-badge': {
    fontSize: '10px',
    display: 'inline-block',
    width: '55px',
    height: '20px',
    lineHeight: '20px',
    textAlign: 'center',
    border: '1px solid black',
    borderRadius: '3px',
    textDecoration: 'none',
    color: 'var(--default-text-color)',
  },
});

export interface BuilderStatsProps {
  readonly builder: BuilderID;
}

export function BuilderStats({ builder }: BuilderStatsProps) {
  const builderLink = getBuilderURLPath(builder);

  const { data, isLoading, isError, error } = usePrpcQuery({
    host: '',
    insecure: location.protocol === 'http:',
    ClientImpl: MiloInternalClientImpl,
    method: 'QueryBuilderStats',
    request: QueryBuilderStatsRequest.fromPartial({
      builder,
    }),
  });
  if (isError) {
    throw error;
  }

  if (isLoading) {
    return (
      <Container>
        <CircularProgress size={15} />
      </Container>
    );
  }

  return (
    <Container>
      <Link href={builderLink} className="stats-badge pending-cell">
        {data?.pendingBuildsCount || 0} pending
      </Link>
      <Link href={builderLink} className="stats-badge running-cell">
        {data?.runningBuildsCount || 0} running
      </Link>
    </Container>
  );
}
