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
import { QueryTestVariantArtifactGroupsRequest } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/resultdb.pb';
import { useResultDbClient } from '@/test_verdict/hooks/prpc_clients';
import { OutputQueryTestVariantArtifactGroupsResponse } from '@/test_verdict/types';

import { useCurrentTime } from './contexts';
import { FormData, parseSearchParam } from './form_data';
import { TestLogListDialog } from './log_list_dialog';
import { TestLogGroup } from './log_table';

// TODO (beining@):
// * search for invocation artifact, and display on a different tab.
// * link to log viewer.
export function TestLogsTab() {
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
        <TestLogsTabTable
          project={project}
          pagerCtx={pagerCtx}
          form={form}
          startTime={startTime}
          endTime={endTime}
        />
        <TestLogListDialog
          project={project}
          form={form}
          startTime={startTime}
          endTime={endTime}
        />
      </>
    )
  );
}

interface TestLogsTabTableProps {
  readonly project: string;
  readonly pagerCtx: PagerContext;
  readonly form: FormData;
  readonly startTime: DateTime;
  readonly endTime: DateTime;
}
function TestLogsTabTable({
  project,
  form,
  pagerCtx,
  startTime,
  endTime,
}: TestLogsTabTableProps) {
  const [searchParams] = useSyncedSearchParams();
  const pageSize = getPageSize(pagerCtx, searchParams);
  const pageToken = getPageToken(pagerCtx, searchParams);
  const client = useResultDbClient();
  const {
    data: resultLogdata,
    isLoading: resultLogIsLoading,
    error: resultLogError,
    isError: resultLogIsError,
  } = useQuery({
    ...client.QueryTestVariantArtifactGroups.query(
      QueryTestVariantArtifactGroupsRequest.fromPartial({
        project: project,
        searchString: FormData.getSearchString(form),
        testIdMatcher: FormData.getTestIDMatcher(form),
        artifactIdMatcher: FormData.getArtifactIDMatcher(form),
        startTime: startTime ? startTime.toISO() : '',
        endTime: endTime ? endTime.toISO() : '',
        pageSize: pageSize,
        pageToken: pageToken,
      }),
    ),
    select: (data) => data as OutputQueryTestVariantArtifactGroupsResponse,
  });
  if (resultLogIsError) {
    const isReqError =
      resultLogError instanceof GrpcError ||
      resultLogError instanceof ProtocolError;
    if (isReqError) {
      return (
        <Alert severity="error">
          <AlertTitle>Failed to load matching logs</AlertTitle>
          {resultLogError.message}
        </Alert>
      );
    }
    throw resultLogError;
  }

  return (
    <>
      <Box
        sx={{
          padding: '10px 0px',
        }}
      >
        {resultLogIsLoading ? (
          <LinearProgress />
        ) : (
          <>
            {resultLogdata.groups.length === 0 && (
              <Box sx={{ padding: '0px 15px' }}>no matching logs</Box>
            )}
            {resultLogdata.groups.map((g) => (
              <TestLogGroup
                project={project}
                group={g}
                key={g.testId + g.variantHash + g.artifactId}
              />
            ))}
          </>
        )}
        <ParamsPager
          pagerCtx={pagerCtx}
          nextPageToken={resultLogdata?.nextPageToken || ''}
        />
      </Box>
    </>
  );
}

export function Component() {
  useTabId('test-logs');

  return (
    // See the documentation for `<LoginPage />` for why we handle error this
    // way.
    <RecoverableErrorBoundary key="test-logs">
      <TestLogsTab />
    </RecoverableErrorBoundary>
  );
}
