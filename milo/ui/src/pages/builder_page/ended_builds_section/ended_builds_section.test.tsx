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

import '@testing-library/jest-dom';
import { render, screen, fireEvent } from '@testing-library/react';
import { DateTime } from 'luxon';

import { usePrpcQuery } from '@/common/hooks/use_prpc_query';
import {
  BuildsService,
  SearchBuildsResponse,
} from '@/common/services/buildbucket';
import { FakeContextProvider } from '@/testing_tools/fakes/fake_context_provider';

import { EndedBuildsSection } from './ended_builds_section';

jest.mock('./ended_builds_table', () => ({
  EndedBuildsTable: () => <></>,
}));

jest.mock('@/common/hooks/use_prpc_query', () => {
  return createSelectiveSpiesFromModule<
    typeof import('@/common/hooks/use_prpc_query')
  >('@/common/hooks/use_prpc_query', ['usePrpcQuery']);
});

const pages: { [pageToken: string]: SearchBuildsResponse } = {
  '': {
    builds: [],
    nextPageToken: 'page2',
  },
  page2: {
    builds: [],
    nextPageToken: 'page3',
  },
  page3: {
    builds: [],
  },
};

describe('EndedBuildsSection', () => {
  let usePrpcQueryMock: jest.MockedFunction<typeof usePrpcQuery>;

  beforeEach(() => {
    jest.useFakeTimers();
    usePrpcQueryMock = jest.mocked(usePrpcQuery);
    jest
      .spyOn(BuildsService.prototype, 'searchBuilds')
      .mockImplementation(async ({ pageToken }) => pages[pageToken || '']);
  });

  afterEach(() => {
    jest.useRealTimers();
  });

  test('should clear page tokens after date filter is reset', async () => {
    render(
      <FakeContextProvider>
        <EndedBuildsSection
          builderId={{ project: 'proj', bucket: 'buck', builder: 'builder' }}
        />
      </FakeContextProvider>
    );
    await jest.runAllTimersAsync();

    const usePrpcQueryCallArgs = {
      host: CONFIGS.BUILDBUCKET.HOST,
      Service: BuildsService,
      method: 'searchBuilds',
      options: expect.anything(),
      request: {
        fields: expect.any(String),
        pageSize: 25,
        predicate: {
          builder: {
            bucket: 'buck',
            builder: 'builder',
            project: 'proj',
          },
          includeExperimental: true,
          status: 'ENDED_MASK',
        },
      },
    };

    expect(usePrpcQueryMock).toHaveBeenCalledWith({
      ...usePrpcQueryCallArgs,
      request: {
        ...usePrpcQueryCallArgs.request,
        pageToken: '',
        predicate: {
          ...usePrpcQueryCallArgs.request.predicate,
          createTime: {
            endTime: undefined,
          },
        },
      },
    });

    usePrpcQueryMock.mockClear();

    fireEvent.click(screen.getByText('Next Page'));
    expect(usePrpcQueryMock).toHaveBeenCalledWith({
      ...usePrpcQueryCallArgs,
      request: {
        ...usePrpcQueryCallArgs.request,
        pageToken: 'page2',
        predicate: {
          ...usePrpcQueryCallArgs.request.predicate,
          createTime: {
            endTime: undefined,
          },
        },
      },
    });
    expect(screen.getByText('Previous Page')).toBeEnabled();
    usePrpcQueryMock.mockClear();

    fireEvent.click(screen.getByTestId('CalendarIcon'));
    fireEvent.click(screen.getByText('Today'));
    expect(usePrpcQueryMock).toHaveBeenCalledWith({
      ...usePrpcQueryCallArgs,
      request: {
        ...usePrpcQueryCallArgs.request,
        // Page token is reset.
        pageToken: '',
        predicate: {
          ...usePrpcQueryCallArgs.request.predicate,
          createTime: {
            endTime: DateTime.now().toISO(),
          },
        },
      },
    });
    // Prev page tokens are purged.
    expect(screen.getByText('Previous Page')).toBeDisabled();
  });
});
