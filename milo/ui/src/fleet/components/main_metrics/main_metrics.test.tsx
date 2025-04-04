// Copyright 2025 The LUCI Authors.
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

import { render, screen } from '@testing-library/react';

import { FakeContextProvider } from '@/testing_tools/fakes/fake_context_provider';

import { MainMetrics, MainMetricsProps } from './main_metrics';

const MOCK_DATA: MainMetricsProps['loloMetrics'] = [
  { title: 'Total', metrics: [{ name: 'devices', value: 440 }] },
  {
    title: 'Task state',
    metrics: [
      { name: 'busy', value: 401 },
      { name: 'idle', value: 40 },
    ],
  },
  {
    title: 'Device state',
    metrics: [
      { name: 'ready', value: 440 },
      { name: 'needManualRepair', value: 440 },
      { name: 'repairFailed', value: 440 },
    ],
  },
];

describe('<MainMetrics />', () => {
  it('should render', async () => {
    render(
      <FakeContextProvider>
        <MainMetrics loloMetrics={MOCK_DATA} />
      </FakeContextProvider>,
    );

    const total = screen.getByText('Total');
    expect(total).toBeVisible();
  });
});
