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
import { Link } from '@mui/material';

import { getBuilderURLPath } from '@/common/tools/url_utils';
import { BuilderID } from '@/proto/go.chromium.org/luci/buildbucket/proto/builder_common';

import { BuilderStats } from './builder_stats';
import { RecentBuilds } from './recent_builds';

const Row = styled.tr({
  height: '40px',
  '& > td': {
    padding: '5px',
  },
  // All columns except the last one shrink to fit.
  '& > td:not(:last-of-type)': {
    width: '1px',
    whiteSpace: 'nowrap',
  },

  '& .pending-cell': {
    backgroundColor: '#ccc',
    color: 'var(--default-text-color)',
  },
  '& .running-cell': {
    backgroundColor: '#fd3',
    color: 'var(--default-text-color)',
  },
  '& .success-cell': {
    backgroundColor: '#8d4',
    color: 'var(--default-text-color)',
  },
  '& .failure-cell': {
    backgroundColor: '#e88',
    color: 'var(--default-text-color)',
  },
  '& .infra_failure-cell': {
    backgroundColor: '#c6c',
    color: 'white',
  },
  '& .canceled-cell': {
    backgroundColor: '#8ef',
    color: 'var(--default-text-color)',
  },
});

export interface BuilderRowProps {
  readonly builder: BuilderID;
  readonly numOfBuilds: number;
}

export function BuilderRow({ builder, numOfBuilds }: BuilderRowProps) {
  return (
    <Row>
      <td>
        <Link href={getBuilderURLPath(builder)}>
          {builder.project}/{builder.bucket}/{builder.builder}
        </Link>
      </td>
      <td>
        <BuilderStats builder={builder} />
      </td>
      <td>
        <RecentBuilds builder={builder} numOfBuilds={numOfBuilds} />
      </td>
    </Row>
  );
}
