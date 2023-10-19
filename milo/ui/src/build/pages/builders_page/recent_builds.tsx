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
import { Fragment } from 'react';

import { BUILD_STATUS_CLASS_MAP } from '@/build/constants';
import { SpecifiedBuildStatus } from '@/build/types';
import { usePrpcQuery } from '@/common/hooks/prpc_query_v2';
import { getBuildURLPathFromBuildData } from '@/common/tools/url_utils';
import { Build } from '@/proto/go.chromium.org/luci/buildbucket/proto/build';
import { BuilderID } from '@/proto/go.chromium.org/luci/buildbucket/proto/builder_common';
import {
  MiloInternalClientImpl,
  QueryRecentBuildsRequest,
} from '@/proto/go.chromium.org/luci/milo/proto/v1/rpc';

const Container = styled.div({
  display: 'flex',
  flexWrap: 'nowrap',
  width: '100%',
  '& > *': {
    flexGrow: '1',
  },
  '& .cell': {
    display: 'inline-block',
    visibility: 'hidden',
    flexGrow: '1',
    height: '20px',
    lineHeight: '20px',
    margin: '0',
    textAlign: 'center',
    border: '1px solid black',
    borderRadius: '3px',
  },
  '& .cell.build': {
    visibility: 'visible',
    textDecoration: 'none',
  },

  '& .cell:not(:first-of-type)': {
    borderLeft: '0px',
  },
  '& .cell:first-of-type:after': {
    content: '"latest"',
  },
});

export interface RecentBuildsProps {
  readonly builder: BuilderID;
  readonly numOfBuilds: number;
}

export function RecentBuilds({ builder, numOfBuilds }: RecentBuildsProps) {
  const { data, isLoading, error, isError } = usePrpcQuery({
    host: '',
    insecure: location.protocol === 'http:',
    ClientImpl: MiloInternalClientImpl,
    method: 'QueryRecentBuilds',
    request: QueryRecentBuildsRequest.fromPartial({
      builder,
      pageSize: numOfBuilds,
    }),
  });
  if (isError) {
    throw error;
  }

  if (isLoading) {
    return <CircularProgress size={15} />;
  }

  return (
    <Container>
      {Array(numOfBuilds)
        .fill(0)
        .map((_, i) => {
          const build = data.builds[i] as
            | NonNullableProps<Build, 'builder'>
            | undefined;
          return (
            <Fragment key={i}>
              {build ? (
                <Link
                  className={`cell build ${
                    BUILD_STATUS_CLASS_MAP[build.status as SpecifiedBuildStatus]
                  }-cell`}
                  href={getBuildURLPathFromBuildData(build)}
                  target="_blank"
                  rel="noreferrer"
                />
              ) : (
                <Link className="cell" />
              )}
            </Fragment>
          );
        })}
    </Container>
  );
}
