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

import { CircularProgress, Link } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { DateTime } from 'luxon';

import { useAuthState, useGetAccessToken } from '../../components/auth_state_provider';
import { PrpcClientExt } from '../../libs/prpc_client_ext';
import { displayCompactDuration } from '../../libs/time_utils';
import { getBuildURLPathFromBuildId } from '../../libs/url_utils';
import { BuilderID, BuildsService, BuildStatus, SearchBuildsRequest } from '../../services/buildbucket';

const PAGE_SIZE = 100;
const FIELD_MASK = 'builds.*.id,builds.*.number,builds.*.startTime';

export interface StartedBuildsSectionProps {
  readonly builderId: BuilderID;
}

export function StartedBuildsSection({ builderId }: StartedBuildsSectionProps) {
  const userIdentity = useAuthState().identity;
  const getAccessToken = useGetAccessToken();

  const req: SearchBuildsRequest = {
    predicate: { builder: builderId, includeExperimental: true, status: BuildStatus.Started },
    pageSize: PAGE_SIZE,
    fields: FIELD_MASK,
  };
  const { data, error } = useQuery({
    queryKey: [userIdentity, BuildsService.SERVICE, 'SearchBuilds', req],
    queryFn: async () => {
      const buildersService = new BuildsService(new PrpcClientExt({ host: CONFIGS.BUILDBUCKET.HOST }, getAccessToken));
      return buildersService.searchBuilds(req);
    },
  });

  if (error) {
    throw error;
  }

  if (!data) {
    return (
      <>
        <h3>Started Builds</h3>
        <CircularProgress />
      </>
    );
  }

  const builds = data.builds || [];
  const now = DateTime.now();

  return (
    <>
      <h3>Started Builds ({data.nextPageToken ? `most recent ${PAGE_SIZE} builds` : builds.length})</h3>
      <ul>
        {builds.map((b) => {
          const [duration] = displayCompactDuration(now.diff(DateTime.fromISO(b.startTime!)));
          return (
            <li key={b.id}>
              <Link href={getBuildURLPathFromBuildId(b.id)}>{b.number || `b${b.id}`}</Link>
              <span> </span>
              [Running for: {duration}]
            </li>
          );
        })}
      </ul>
    </>
  );
}
