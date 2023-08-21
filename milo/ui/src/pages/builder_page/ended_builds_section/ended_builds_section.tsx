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

import { Box, Button, ToggleButton, ToggleButtonGroup } from '@mui/material';
import { DateTimePicker } from '@mui/x-date-pickers';
import { DateTime } from 'luxon';
import { useRef, useState } from 'react';

import { usePrpcQuery } from '@/common/hooks/use_prpc_query';
import {
  BuilderID,
  BuildsService,
  BuildStatusMask,
} from '@/common/services/buildbucket';
import { SHORT_TIME_FORMAT } from '@/common/tools/time_utils';
import { HrefLink } from '@/generic_libs/components/href_link';

import { useGetSearchStateURL, useSearchState } from './common';
import { EndedBuildTable } from './ended_build_table';

const FIELD_MASK =
  'builds.*.status,builds.*.id,builds.*.number,builds.*.createTime,builds.*.endTime,builds.*.startTime,' +
  'builds.*.output.gitilesCommit,builds.*.input.gitilesCommit,builds.*.input.gerritChanges,builds.*.summaryMarkdown';

export interface EndedBuildsSectionProps {
  readonly builderId: BuilderID;
}

export function EndedBuildsSection({ builderId }: EndedBuildsSectionProps) {
  const [searchState, setSearchState] = useSearchState();
  const getSearchStateURL = useGetSearchStateURL();

  // There could be a lot of prev pages. Do not keep those tokens in the URL.
  const [prevPageTokens, setPrevPageTokens] = useState(() => {
    // If there's a page token when the component is FIRST INITIALIZED, allow
    // users to go back to the first page by inserting a blank page token.
    return searchState.pageToken ? [''] : [];
  });

  const headingRef = useRef<HTMLHeadingElement>(null);

  const { data, error, isError, isLoading, isPreviousData } = usePrpcQuery({
    host: SETTINGS.buildbucket.host,
    Service: BuildsService,
    method: 'searchBuilds',
    request: {
      predicate: {
        builder: builderId,
        includeExperimental: true,
        status: BuildStatusMask.EndedMask,
        createTime: {
          endTime: searchState.createdBefore?.toISO(),
        },
      },
      pageSize: searchState.pageSize,
      pageToken: searchState.pageToken,
      fields: FIELD_MASK,
    },
    options: { keepPreviousData: true },
  });

  if (isError) {
    throw error;
  }

  const prevPageToken = prevPageTokens.length
    ? prevPageTokens[prevPageTokens.length - 1]
    : null;
  const nextPageToken =
    !isPreviousData && data?.nextPageToken ? data?.nextPageToken : null;
  return (
    <>
      <h3 ref={headingRef}>Ended Builds</h3>
      <Box>
        <DateTimePicker
          label="Created Before"
          format={SHORT_TIME_FORMAT}
          value={searchState.createdBefore}
          // Buildbucket only retain builds for ~1.5 years. No point going
          // further than that.
          minDate={DateTime.now().minus({ year: 1, months: 6 })}
          disableFuture
          slotProps={{
            actionBar: {
              actions: ['today', 'clear', 'cancel', 'accept'],
            },
            textField: {
              size: 'small',
            },
          }}
          onAccept={(t) => {
            setPrevPageTokens([]);
            setSearchState({
              ...searchState,
              pageToken: '',
              createdBefore: t,
            });
            headingRef.current?.scrollIntoView();
          }}
        />
      </Box>
      <EndedBuildTable
        endedBuilds={data?.builds || []}
        isLoading={isLoading || isPreviousData}
      />
      <Box sx={{ mt: '5px' }}>
        Page Size:{' '}
        <ToggleButtonGroup exclusive value={searchState.pageSize} size="small">
          {[25, 50, 100, 200].map((s) => (
            <ToggleButton
              key={s}
              LinkComponent={HrefLink}
              href={getSearchStateURL({
                ...searchState,
                pageSize: s,
              })}
              value={s}
            >
              {s}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>{' '}
        <Button
          disabled={prevPageToken === null}
          LinkComponent={HrefLink}
          href={getSearchStateURL({
            ...searchState,
            pageToken: prevPageToken || '',
          })}
          onClick={(e) => {
            if (e.altKey || e.ctrlKey || e.shiftKey || e.metaKey) {
              return;
            }

            setPrevPageTokens(prevPageTokens.slice(0, -1));
            headingRef.current?.scrollIntoView();
          }}
        >
          Previous Page
        </Button>
        <Button
          disabled={nextPageToken === null}
          LinkComponent={HrefLink}
          href={getSearchStateURL({
            ...searchState,
            pageToken: nextPageToken || '',
          })}
          onClick={(e) => {
            if (e.altKey || e.ctrlKey || e.shiftKey || e.metaKey) {
              return;
            }

            setPrevPageTokens([...prevPageTokens, searchState.pageToken]);
            headingRef.current?.scrollIntoView();
          }}
        >
          Next Page
        </Button>
      </Box>
    </>
  );
}
