// Copyright 2024 The LUCI Authors.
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

import { GrpcError, ProtocolError } from '@chopsui/prpc-client';
import { Box, Alert, AlertTitle } from '@mui/material';
import LinearProgress from '@mui/material/LinearProgress';
import { useQuery } from '@tanstack/react-query';
import { DateTime } from 'luxon';
import { useEffect } from 'react';
import { useParams } from 'react-router-dom';

import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import {
  ParamsPager,
  getPageSize,
  getPageToken,
} from '@/common/components/params_pager';
import {
  emptyPageTokenUpdater,
  usePagerContext,
} from '@/common/components/params_pager';
import { PagerContext } from '@/common/components/params_pager/context';
import { getAbsoluteStartEndTime } from '@/common/components/time_range_selector';
import { useTabId } from '@/generic_libs/components/routed_tabs';
import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';
import { QueryInvocationVariantArtifactGroupsRequest } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/resultdb.pb';
import { useResultDbClient } from '@/test_verdict/hooks/prpc_clients';
import { OutputQueryInvocationVariantArtifactGroupsResponse } from '@/test_verdict/types';

import { useCurrentTime } from './contexts';
import { FormData, parseSearchParam } from './form_data';
import { InvocationLogListDialog } from './log_list_dialog';
import { InvocationLogGroup } from './log_table';

// TODO (beining@):
// * search for invocation artifact, and display on a different tab.
// * link to log viewer.
export function SharedLogsTab() {
  const { project } = useParams();
  if (!project) {
    throw new Error('project must be set');
  }

  const pagerCtx = usePagerContext({
    pageSizeOptions: [10, 20, 50, 100],
    defaultPageSize: 10,
  });

  const [searchParams] = useSyncedSearchParams();

  const form = searchParams.get('filter')
    ? parseSearchParam(searchParams)
    : null;

  const now = useCurrentTime();
  const { startTime, endTime } = getAbsoluteStartEndTime(searchParams, now);
  // Reset the pagination information when form data changes.
  useEffect(() => {
    emptyPageTokenUpdater(pagerCtx);
  }, [form, pagerCtx]);
  // TODO: only perform the search after some validation.
  return (
    form &&
    startTime &&
    endTime && (
      <>
        <SharedLogsTabTable
          project={project}
          pagerCtx={pagerCtx}
          form={form}
          startTime={startTime}
          endTime={endTime}
        />
        <InvocationLogListDialog
          project={project}
          form={form}
          startTime={startTime}
          endTime={endTime}
        />
      </>
    )
  );
}

interface SharedLogsTabTableProps {
  readonly project: string;
  readonly pagerCtx: PagerContext;
  readonly form: FormData;
  readonly startTime: DateTime;
  readonly endTime: DateTime;
}
function SharedLogsTabTable({
  project,
  form,
  pagerCtx,
  startTime,
  endTime,
}: SharedLogsTabTableProps) {
  const [searchParams] = useSyncedSearchParams();
  const pageSize = getPageSize(pagerCtx, searchParams);
  const pageToken = getPageToken(pagerCtx, searchParams);
  const client = useResultDbClient();
  const {
    data: invLogdata,
    isLoading: invLogIsLoading,
    error: invLogError,
    isError: invLogIsError,
  } = useQuery({
    ...client.QueryInvocationVariantArtifactGroups.query(
      QueryInvocationVariantArtifactGroupsRequest.fromPartial({
        project: project,
        searchString: FormData.getSearchString(form),
        artifactIdMatcher: FormData.getArtifactIDMatcher(form),
        startTime: startTime.toISO(),
        endTime: endTime.toISO(),
        pageSize: pageSize,
        pageToken: pageToken,
      }),
    ),
    // Only enable searching invocation level artifact when test id is empty.
    enabled: form.testIDStr === '',
    select: (data) =>
      data as OutputQueryInvocationVariantArtifactGroupsResponse,
  });
  if (invLogIsError) {
    const isReqError =
      invLogError instanceof GrpcError || invLogError instanceof ProtocolError;
    if (isReqError) {
      return (
        <Alert severity="error">
          <AlertTitle>Failed to load matching logs</AlertTitle>
          {invLogError.message}
        </Alert>
      );
    }
    throw invLogError;
  }

  return (
    <>
      <Box
        sx={{
          padding: '10px 0px',
        }}
      >
        {invLogIsLoading ? (
          <LinearProgress />
        ) : (
          <>
            {invLogdata.groups.length === 0 && (
              <Box sx={{ padding: '0px 15px' }}>no matching logs</Box>
            )}
            {invLogdata.groups.map((g) => (
              <InvocationLogGroup
                project={project}
                group={g}
                key={g.variantUnionHash + g.artifactId}
              />
            ))}
          </>
        )}
        <ParamsPager
          pagerCtx={pagerCtx}
          nextPageToken={invLogdata?.nextPageToken || ''}
        />
      </Box>
    </>
  );
}

export function Component() {
  useTabId('shared-logs');

  return (
    // See the documentation for `<LoginPage />` for why we handle error this
    // way.
    <RecoverableErrorBoundary key="shared-logs">
      <SharedLogsTab />
    </RecoverableErrorBoundary>
  );
}
