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

import { Box, Button, CircularProgress, Input } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';

import { useAuthState, useGetAccessToken } from '../../../components/auth_state_provider';
import { PrpcClientExt } from '../../../libs/prpc_client_ext';
import { BuilderID, BuildsService, BuildStatusMask, SearchBuildsRequest } from '../../../services/buildbucket';
import { EndedBuildsTable } from './ended_builds_table';

const DEFAULT_PAGE_SIZE = 25;
const FIELD_MASK =
  'builds.*.status,builds.*.id,builds.*.number,builds.*.createTime,builds.*.endTime,builds.*.startTime,' +
  'builds.*.output.gitilesCommit,builds.*.input.gitilesCommit,builds.*.summaryMarkdown';

export interface EndedBuildsSectionProps {
  readonly builderId: BuilderID;
}

export function EndedBuildsSection({ builderId }: EndedBuildsSectionProps) {
  const userIdentity = useAuthState().identity;
  const getAccessToken = useGetAccessToken();
  const [searchParam, setSearchParams] = useSearchParams();

  const [pageSize, setPageSize] = useState(() => Number(searchParam.get('limit')) || DEFAULT_PAGE_SIZE);
  const [pageTokens, setPageTokens] = useState(() => {
    const cursor = searchParam.get('cursor');
    return cursor ? ['', cursor] : [''];
  });
  const currentPageToken = pageTokens[pageTokens.length - 1];

  useEffect(() => {
    if (pageSize === DEFAULT_PAGE_SIZE) {
      searchParam.delete('limit');
    } else {
      searchParam.set('limit', String(pageSize));
    }
    if (!currentPageToken) {
      searchParam.delete('cursor');
    } else {
      searchParam.set('cursor', currentPageToken);
    }
    setSearchParams(searchParam);
  }, [pageSize, pageTokens[pageTokens.length - 1]]);

  const req: SearchBuildsRequest = {
    predicate: { builder: builderId, includeExperimental: true, status: BuildStatusMask.EndedMask },
    pageSize,
    pageToken: currentPageToken,
    fields: FIELD_MASK,
  };
  const { data, error } = useQuery({
    queryKey: [userIdentity, BuildsService.SERVICE, 'SearchBuilds', req],
    queryFn: async () => {
      const buildersService = new BuildsService(new PrpcClientExt({ host: CONFIGS.BUILDBUCKET.HOST }, getAccessToken));
      return buildersService.searchBuilds(req);
    },
    keepPreviousData: true,
  });

  if (error) {
    throw error;
  }

  if (!data) {
    return (
      <>
        <h3>Ended Builds</h3>
        <CircularProgress />
      </>
    );
  }

  return (
    <>
      <h3>Ended Builds</h3>
      <EndedBuildsTable endedBuilds={data.builds || []} />
      <Box>
        Page Size:{' '}
        <Input
          type="number"
          inputProps={{ min: 25, max: 100 }}
          sx={{ width: 40 }}
          value={pageSize}
          onChange={(e) => setPageSize(Number(e.target.value))}
        />
        <Button
          onClick={() => setPageTokens(pageTokens.slice(0, pageTokens.length - 1))}
          disabled={pageTokens.length === 1}
        >
          Previous Page
        </Button>
        <Button onClick={() => setPageTokens([...pageTokens, data.nextPageToken!])} disabled={!data.nextPageToken}>
          Next Page
        </Button>
      </Box>
    </>
  );
}
