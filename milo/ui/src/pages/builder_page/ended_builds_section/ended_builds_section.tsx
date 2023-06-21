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
import { useState } from 'react';
import { useSearchParams } from 'react-router-dom';

import { usePrpcQuery } from '@/common/hooks/use_prpc_query';
import {
  BuilderID,
  BuildsService,
  BuildStatusMask,
} from '@/common/services/buildbucket';
import { useStore } from '@/common/store';
import { ExpandableEntriesState } from '@/common/store/expandable_entries_state';
import { SummaryDisplayOption } from '@/common/store/user_config/builder_page_config';

import { EndedBuildsTable } from './ended_builds_table';
import { EndedBuildsTableDisplayConfig } from './ended_builds_table_display_config';

const DEFAULT_PAGE_SIZE = 25;
const FIELD_MASK =
  'builds.*.status,builds.*.id,builds.*.number,builds.*.createTime,builds.*.endTime,builds.*.startTime,' +
  'builds.*.output.gitilesCommit,builds.*.input.gitilesCommit,builds.*.input.gerritChanges,builds.*.summaryMarkdown';

export interface EndedBuildsSectionProps {
  readonly builderId: BuilderID;
}

export function EndedBuildsSection({ builderId }: EndedBuildsSectionProps) {
  const [searchParam, setSearchParams] = useSearchParams();

  const pageSize = Number(searchParam.get('limit')) || DEFAULT_PAGE_SIZE;
  const setPageSize = (newPageSize: number) => {
    if (newPageSize === DEFAULT_PAGE_SIZE) {
      searchParam.delete('limit');
    } else {
      searchParam.set('limit', String(newPageSize));
    }
    setSearchParams(searchParam);
  };

  const currentPageToken = searchParam.get('cursor') || '';
  const setCurrentPageToken = (newPageToken: string) => {
    if (!newPageToken) {
      searchParam.delete('cursor');
    } else {
      searchParam.set('cursor', newPageToken);
    }
    setSearchParams(searchParam);
  };

  // There could be a lot of prev pages. Do not keep those tokens in the URL.
  const [prevPageTokens, setPrevPageTokens] = useState(() => {
    // If there's a page token when the component is FIRST INITIALIZED, allow
    // users to go back to the first page by inserting a blank page token.
    return currentPageToken ? [''] : [];
  });

  // The config is only used during initialization.
  // Don't need to declare the component as an observable.
  const config = useStore().userConfig.builderPage;

  const [tableState] = useState(() =>
    ExpandableEntriesState.create({
      defaultExpanded:
        config.summaryDisplayOption === SummaryDisplayOption.ExpandByDefault,
    })
  );

  const { data, error, isError, isLoading, isPreviousData } = usePrpcQuery({
    host: CONFIGS.BUILDBUCKET.HOST,
    Service: BuildsService,
    method: 'searchBuilds',
    request: {
      predicate: {
        builder: builderId,
        includeExperimental: true,
        status: BuildStatusMask.EndedMask,
      },
      pageSize,
      pageToken: currentPageToken,
      fields: FIELD_MASK,
    },
    options: { keepPreviousData: true },
  });

  if (isError) {
    throw error;
  }

  return (
    <>
      <h3>Ended Builds</h3>
      <EndedBuildsTableDisplayConfig tableState={tableState} />
      {isLoading ? (
        <CircularProgress />
      ) : (
        <>
          <EndedBuildsTable
            endedBuilds={data.builds || []}
            tableState={tableState}
          />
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
              disabled={!prevPageTokens.length}
              onClick={() => {
                const newPrevPageTokens = prevPageTokens.slice();
                // The button is disabled when `newPrevPageTokens` is empty.
                // eslint-disable-next-line @typescript-eslint/no-non-null-assertion
                setCurrentPageToken(newPrevPageTokens.pop()!);
                setPrevPageTokens(newPrevPageTokens);
              }}
            >
              Previous Page
            </Button>
            <Button
              disabled={isPreviousData || !data.nextPageToken}
              onClick={() => {
                // The button is disabled when `nextPageToken` is empty.
                // eslint-disable-next-line @typescript-eslint/no-non-null-assertion
                setCurrentPageToken(data.nextPageToken!);
                setPrevPageTokens([...prevPageTokens, currentPageToken]);
              }}
            >
              Next Page
            </Button>
          </Box>
        </>
      )}
    </>
  );
}
