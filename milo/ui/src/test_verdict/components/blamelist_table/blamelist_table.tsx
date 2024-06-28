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

import { UseQueryOptions, useQueries } from '@tanstack/react-query';
import { debounce } from 'lodash-es';
import { useState } from 'react';

import { BatchedClustersClientProvider } from '@/analysis/hooks/batched_clusters_client';
import { useTestVariantBranchesClient } from '@/analysis/hooks/prpc_clients';
import {
  OutputQuerySourcePositionsResponse,
  OutputTestVariantBranch,
} from '@/analysis/types';
import {
  AuthorContentCell,
  AuthorHeadCell,
  CommitTableRow,
  PositionContentCell,
  PositionHeadCell,
  TimeContentCell,
  TimeHeadCell,
  TitleContentCell,
  TitleHeadCell,
  ToggleContentCell,
  ToggleHeadCell,
  VirtualizedCommitTable,
} from '@/gitiles/components/commit_table';
import { useCrRevClient, useGitilesClient } from '@/gitiles/hooks/prpc_client';
import {
  getGitilesHostProject,
  getGitilesRepoURL,
} from '@/gitiles/tools/utils';
import { OutputLogResponse } from '@/gitiles/types';
import {
  QuerySourcePositionsRequest,
  QuerySourcePositionsResponse,
} from '@/proto/go.chromium.org/luci/analysis/proto/v1/test_variant_branches.pb';
import {
  LogRequest,
  LogResponse,
} from '@/proto/go.chromium.org/luci/common/proto/gitiles/gitiles.pb';
import { NumberingRequest } from '@/proto/infra/appengine/cr-rev/frontend/api/v1/service.pb';

import { EntryContent } from './entry_content';
import { BlamelistContextProvider } from './provider';
import { SegmentContentCell, SegmentHeadCell } from './segment_column';
import {
  VerdictsStatusHeadCell,
  VerdictStatusesContentCell,
} from './verdicts_status_column';

const PAGE_SIZE = 1000;

function getOffset(lastPosition: string, position: string) {
  return parseInt(lastPosition) - parseInt(position);
}

function getPosition(lastPosition: string, offset: number) {
  return (parseInt(lastPosition) - offset).toString();
}

export interface BlamelistTable {
  readonly testVariantBranch: OutputTestVariantBranch;
  readonly focusCommitPosition?: string | null;
  readonly customScrollParent?: HTMLElement;
}

export function BlamelistTable({
  testVariantBranch,
  customScrollParent,
  focusCommitPosition,
}: BlamelistTable) {
  const [pageStart, setPageStart] = useState(0);
  const [pageEnd, setPageEnd] = useState(0);
  const [handleRangeChanged] = useState(() =>
    debounce((itemStart: number, itemEnd: number) => {
      setPageStart(Math.floor(itemStart / PAGE_SIZE));
      setPageEnd(Math.ceil(itemEnd / PAGE_SIZE));
    }, 500),
  );

  const segments = testVariantBranch.segments;
  const lastPosition = segments[0].endPosition;
  const firstPosition = segments[segments.length - 1].startPosition;

  const crRevClient = useCrRevClient();
  const numberingQuery = useQueries({
    queries: Array(pageEnd - pageStart)
      .fill(undefined)
      .map((_, i) =>
        crRevClient.Numbering.query(
          NumberingRequest.fromPartial({
            host: getGitilesHostProject(testVariantBranch.ref.gitiles.host),
            repository: testVariantBranch.ref.gitiles.project,
            positionRef: testVariantBranch.ref.gitiles.ref,
            positionNumber: getPosition(
              lastPosition,
              (pageStart + i) * PAGE_SIZE,
            ),
          }),
        ),
      ),
  });
  for (const { isError, error } of numberingQuery) {
    if (isError) {
      throw error;
    }
  }

  const gitilesClient = useGitilesClient(testVariantBranch.ref.gitiles.host);
  type GitilesQueryOpts = UseQueryOptions<
    LogResponse,
    unknown,
    OutputLogResponse
  >;
  const gitilesQueries = useQueries({
    queries: numberingQuery.map<GitilesQueryOpts>((q) => ({
      ...gitilesClient.Log.query(
        LogRequest.fromPartial({
          project: testVariantBranch.ref.gitiles.project,
          committish: q.data?.gitHash,
          pageSize: PAGE_SIZE,
        }),
      ),
      select: (data) => data as OutputLogResponse,
      enabled: !q.isLoading,
    })),
  });
  for (const { isError, error } of gitilesQueries) {
    if (isError) {
      throw error;
    }
  }

  const tvbClient = useTestVariantBranchesClient();
  type VerdictsQueryOpts = UseQueryOptions<
    QuerySourcePositionsResponse,
    unknown,
    OutputQuerySourcePositionsResponse
  >;
  const verdictQueries = useQueries({
    queries: Array(pageEnd - pageStart)
      .fill(undefined)
      .map<VerdictsQueryOpts>((_, i) => ({
        ...tvbClient.QuerySourcePositions.query(
          QuerySourcePositionsRequest.fromPartial({
            project: testVariantBranch.project,
            testId: testVariantBranch.testId,
            variantHash: testVariantBranch.variantHash,
            refHash: testVariantBranch.refHash,
            startSourcePosition: getPosition(
              lastPosition,
              (pageStart + i) * PAGE_SIZE,
            ),
            pageSize: PAGE_SIZE,
          }),
        ),
        select: (data) => data as OutputQuerySourcePositionsResponse,
        // The query is expensive and the blamelist should be stable anyway.
        refetchOnWindowFocus: false,
        staleTime: Infinity,
      })),
  });
  for (const { isError, error } of verdictQueries) {
    if (isError) {
      throw error;
    }
  }

  return (
    <BlamelistContextProvider testVariantBranch={testVariantBranch}>
      <BatchedClustersClientProvider>
        <VirtualizedCommitTable
          repoUrl={getGitilesRepoURL(testVariantBranch.ref.gitiles)}
          customScrollParent={customScrollParent}
          rangeChanged={(r) => handleRangeChanged(r.startIndex, r.endIndex + 1)}
          increaseViewportBy={1000}
          initialTopMostItemIndex={
            focusCommitPosition
              ? getOffset(lastPosition, focusCommitPosition)
              : 0
          }
          totalCount={getOffset(lastPosition, firstPosition) + 1}
          fixedHeaderContent={() => (
            <>
              <SegmentHeadCell />
              <ToggleHeadCell hotkey="x" />
              <VerdictsStatusHeadCell />
              <PositionHeadCell />
              <TimeHeadCell />
              <AuthorHeadCell />
              <TitleHeadCell />
            </>
          )}
          itemContent={(i) => {
            const position = getPosition(lastPosition, i);
            const pageIndex = Math.floor(i / PAGE_SIZE) - pageStart;
            const itemIndex = i % PAGE_SIZE;
            const verdictPage = verdictQueries[pageIndex]?.data;
            const verdicts = verdictPage?.sourcePositions[itemIndex].verdicts;
            const commitPage = gitilesQueries[pageIndex]?.data;
            const commit = commitPage?.log[itemIndex];

            return (
              <CommitTableRow
                commit={commit || null}
                content={<EntryContent verdicts={verdicts || null} />}
              >
                <SegmentContentCell position={position} />
                <ToggleContentCell />
                <VerdictStatusesContentCell testVerdicts={verdicts || null} />
                <PositionContentCell position={position} />
                <TimeContentCell />
                <AuthorContentCell />
                <TitleContentCell />
              </CommitTableRow>
            );
          }}
          sx={{ '& td:last-of-type': { flexGrow: 0 } }}
        />
      </BatchedClustersClientProvider>
    </BlamelistContextProvider>
  );
}
