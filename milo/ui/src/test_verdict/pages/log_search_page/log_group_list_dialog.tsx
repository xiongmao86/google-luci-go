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

import { Close } from '@mui/icons-material';
import {
  Box,
  Dialog,
  DialogContent,
  DialogTitle,
  Button,
  CircularProgress,
} from '@mui/material';
import { InfiniteData, useInfiniteQuery } from '@tanstack/react-query';
import { useMemo } from 'react';

import {
  ArtifactContentMatcher,
  QueryTestVariantArtifactsRequest,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/resultdb.pb';
import { useResultDbClient } from '@/test_verdict/hooks/prpc_clients';
import { OutputQueryTestVariantArtifactsResponse } from '@/test_verdict/types';

import { useLogGroupListDispatch, useLogGroupListState } from './contexts';
import { FormData } from './form_data';
import { LogSnippetRow } from './log_table/log_snippet_row';

export interface LogGroupListDialogProps {
  readonly project: string;
  readonly form: FormData;
}

export function LogGroupListDialog({ project, form }: LogGroupListDialogProps) {
  const dispatch = useLogGroupListDispatch();
  const state = useLogGroupListState();
  const { logGroupIdentifer } = state;
  if (!logGroupIdentifer) {
    return <></>;
  }

  return (
    <Dialog
      open
      onClose={() => dispatch({ type: 'dismiss' })}
      maxWidth={false}
      fullWidth
      disableScrollLock
      sx={{
        '& .MuiDialog-paper': {
          margin: 0,
          maxWidth: '100%',
          width: '100%',
          maxHeight: '70%',
          height: '70%',
          position: 'absolute',
          bottom: 0,
          borderRadius: 0,
          overscrollBehavior: 'contain',
        },
      }}
    >
      <DialogTitle
        sx={{
          padding: 0,
          display: 'grid',
          gridTemplateColumns: '1fr 24px',
          borderBottom: 'solid 1px var(--divider-color)',
          backgroundColor: 'var(--block-background-color)',
          fontSize: '16px',
        }}
      >
        <table>
          <tbody>
            <tr>
              <td width="1px" style={{ whiteSpace: 'nowrap' }}>
                Test ID:
              </td>
              <td css={{ fontWeight: 400 }}>
                {/* <Link href={getGitilesCommitURL(testVariantBranch.ref.gitiles)}>
                  {testVariantBranch.ref.gitiles.ref}
                </Link> */}
                {logGroupIdentifer.testID}
              </td>
            </tr>
            <tr>
              <td width="1px" style={{ whiteSpace: 'nowrap' }}>
                Variant:
              </td>
              <td css={{ fontWeight: 400 }}>
                {JSON.stringify(logGroupIdentifer.variant?.def || {})}
              </td>
            </tr>
            <tr>
              <td width="1px" style={{ whiteSpace: 'nowrap' }}>
                Log file:
              </td>
              <td css={{ fontWeight: 400 }}>{logGroupIdentifer.artifactID}</td>
            </tr>
          </tbody>
        </table>
        <Box
          title="press esc to close the log group overlay"
          onClick={() => dispatch({ type: 'dismiss' })}
        >
          <Close
            css={{
              color: 'red',
              cursor: 'pointer',
              verticalAlign: 'bottom',
              paddingBottom: '4px',
            }}
          />
        </Box>
      </DialogTitle>
      <DialogContent>
        <LogGroupList
          project={project}
          testId={logGroupIdentifer.testID}
          variantHash={logGroupIdentifer.variantHash}
          artifactId={logGroupIdentifer.artifactID}
          searchString={FormData.getSearchString(form)}
          startTime={form.startTime ? form.startTime.toString() : ''}
          endTime={form.endTime ? form.endTime.toString() : ''}
        />
      </DialogContent>
    </Dialog>
  );
}

interface LogGroupListProps {
  readonly project: string;
  readonly testId: string;
  readonly variantHash: string;
  readonly artifactId: string;
  readonly searchString?: ArtifactContentMatcher;
  readonly startTime: string;
  readonly endTime: string;
}
export function LogGroupList({
  project,
  searchString,
  startTime,
  endTime,
  testId,
  variantHash,
  artifactId,
}: LogGroupListProps) {
  const client = useResultDbClient();

  const {
    data,
    isLoading,
    error,
    isError,
    fetchNextPage,
    isFetchingNextPage,
    hasNextPage,
  } = useInfiniteQuery({
    ...client.QueryTestVariantArtifacts.queryPaged(
      QueryTestVariantArtifactsRequest.fromPartial({
        project,
        searchString,
        testId,
        variantHash,
        artifactId,
        startTime,
        endTime,
      }),
    ),
    select: (data) =>
      data as InfiniteData<OutputQueryTestVariantArtifactsResponse>,
  });
  const matchingLogs = useMemo(
    () => data?.pages.flatMap((p) => p.artifacts) || [],
    [data],
  );

  if (isError) {
    throw error;
  }
  if (isLoading) {
    return <CircularProgress sx={{ fontSize: '16px' }} />;
  }
  return (
    <>
      {matchingLogs.map((a) => (
        <LogSnippetRow artifact={a} key={a.name} />
      ))}
      {isFetchingNextPage && <CircularProgress sx={{ font: '14px' }} />}
      {hasNextPage && (
        <Button onClick={() => fetchNextPage()}>Load more</Button>
      )}
    </>
  );
}
