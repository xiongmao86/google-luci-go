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

import {
  render,
  screen,
  waitForElementToBeRemoved,
} from '@testing-library/react';
import fetchMock from 'fetch-mock-jest';

import {
  createMockAnalysis,
  mockErrorQueryingAnalysis,
  mockErrorQueryingBuild,
  mockGetBuild,
  mockNoBuild,
  mockQueryAnalysis,
} from '@/bisection/testing_tools/mocks/analysis_mock';
import { Analysis } from '@/proto/go.chromium.org/luci/bisection/proto/v1/analyses.pb';
import { Build } from '@/proto/go.chromium.org/luci/buildbucket/proto/build.pb';
import { Status as BuildStatus } from '@/proto/go.chromium.org/luci/buildbucket/proto/common.pb';
import { Step } from '@/proto/go.chromium.org/luci/buildbucket/proto/step.pb';
import { FakeContextProvider } from '@/testing_tools/fakes/fake_context_provider';

import { SearchAnalysisTable } from './search_analysis_table';

const FAILED_STEP: Step = Step.fromPartial({
  name: 'compile',
  status: BuildStatus.FAILURE,
});

const SUCCESS_STEP: Step = Step.fromPartial({
  name: 'test',
  status: BuildStatus.SUCCESS,
});

const FAKE_BUILD_WITH_FAILURE = Build.fromPartial({
  id: '123456789123456789',
  steps: [SUCCESS_STEP, FAILED_STEP],
});

const FAKE_BUILD_NO_FAILURE = Build.fromPartial({
  id: '987654321098765432',
  steps: [SUCCESS_STEP],
});

describe('<SearchAnalysisTable />', () => {
  afterEach(() => {
    fetchMock.mockClear();
    fetchMock.reset();
  });

  test('if a matching analysis is displayed when a build has a failed step', async () => {
    const bbid = '123456789123456789';
    const mockAnalyses: Analysis[] = [createMockAnalysis(bbid)];
    mockQueryAnalysis(mockAnalyses);
    mockGetBuild(bbid, FAKE_BUILD_WITH_FAILURE);

    render(
      <FakeContextProvider>
        <SearchAnalysisTable bbid={bbid} />
      </FakeContextProvider>,
    );

    await waitForElementToBeRemoved(() => screen.queryByRole('progressbar'));

    mockAnalyses.forEach((mockAnalysis) => {
      const analysisBuildLink = screen.getByText(mockAnalysis.firstFailedBbid);
      expect(analysisBuildLink).toBeInTheDocument();
      expect(analysisBuildLink.getAttribute('href')).not.toBe('');
    });
  });

  test('if a related analysis is displayed', async () => {
    const bbid = '123456789123456789';
    const relatedBbid = '124';
    const mockAnalyses: Analysis[] = [createMockAnalysis(bbid)];
    mockQueryAnalysis(mockAnalyses);
    mockGetBuild(relatedBbid, FAKE_BUILD_WITH_FAILURE);

    render(
      <FakeContextProvider>
        <SearchAnalysisTable bbid={relatedBbid} />
      </FakeContextProvider>,
    );

    await waitForElementToBeRemoved(() => screen.queryByRole('progressbar'));

    mockAnalyses.forEach((mockAnalysis) => {
      const analysisBuildLink = screen.getByText(mockAnalysis.firstFailedBbid);
      expect(analysisBuildLink).toBeInTheDocument();
      expect(analysisBuildLink.getAttribute('href')).not.toBe('');
    });

    expect(screen.getByRole('alert')).toBeInTheDocument();
    expect(screen.getByText('Found related analysis')).toBeInTheDocument();
  });

  test('if an appropriate message is displayed for a build with no failed step', async () => {
    const bbid = '987654321098765432';
    mockGetBuild(bbid, FAKE_BUILD_NO_FAILURE);

    render(
      <FakeContextProvider>
        <SearchAnalysisTable bbid={bbid} />
      </FakeContextProvider>,
    );

    await waitForElementToBeRemoved(() => screen.queryByRole('progressbar'));

    expect(
      screen.getByText(`No analysis found for build ${bbid}`),
    ).toBeInTheDocument();
  });

  test('if an appropriate message is displayed for no analysis', async () => {
    const bbid = '123456789123456789';
    const mockAnalyses: Analysis[] = [];
    mockQueryAnalysis(mockAnalyses);
    mockGetBuild(bbid, FAKE_BUILD_WITH_FAILURE);

    render(
      <FakeContextProvider>
        <SearchAnalysisTable bbid={bbid} />
      </FakeContextProvider>,
    );

    await waitForElementToBeRemoved(() => screen.queryByRole('progressbar'));

    expect(screen.queryAllByRole('link')).toHaveLength(0);
    expect(
      screen.getByText(`No analysis found for build ${bbid}`),
    ).toBeInTheDocument();
  });

  test('if an appropriate message is displayed for an error querying analysis', async () => {
    const bbid = '123';
    mockErrorQueryingAnalysis();
    mockGetBuild(bbid, FAKE_BUILD_WITH_FAILURE);

    render(
      <FakeContextProvider>
        <SearchAnalysisTable bbid={bbid} />
      </FakeContextProvider>,
    );

    await waitForElementToBeRemoved(() => screen.queryByRole('progressbar'));

    expect(screen.getByText('Issue searching by build')).toBeInTheDocument();
    expect(screen.queryByText('Buildbucket ID')).not.toBeInTheDocument();
  });

  test('if an appropriate message is displayed for an error querying build', async () => {
    const bbid = '123';
    mockErrorQueryingBuild();

    render(
      <FakeContextProvider>
        <SearchAnalysisTable bbid={bbid} />
      </FakeContextProvider>,
    );

    await waitForElementToBeRemoved(() => screen.queryByRole('progressbar'));

    expect(
      screen.getByText(`Error fetching build ${bbid}`),
    ).toBeInTheDocument();
    expect(screen.queryByText('Buildbucket ID')).not.toBeInTheDocument();
  });

  test('if an appropriate message is displayed for no build', async () => {
    const bbid = '123';
    mockNoBuild();

    render(
      <FakeContextProvider>
        <SearchAnalysisTable bbid={bbid} />
      </FakeContextProvider>,
    );

    await waitForElementToBeRemoved(() => screen.queryByRole('progressbar'));

    expect(screen.getByText(`Build ${bbid} not found`)).toBeInTheDocument();
    expect(screen.queryByText('Buildbucket ID')).not.toBeInTheDocument();
  });
});
