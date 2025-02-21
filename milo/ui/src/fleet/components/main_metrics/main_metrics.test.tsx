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

import { useQuery } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';

import { useFleetConsoleClient } from '@/fleet/hooks/prpc_clients';
import { CountDevicesRequest } from '@/proto/infra/fleetconsole/api/fleetconsolerpc/service.pb';
import { FakeContextProvider } from '@/testing_tools/fakes/fake_context_provider';

import { MainMetrics } from './main_metrics';

function TestComponent() {
  const client = useFleetConsoleClient();
  const countQuery = useQuery(
    client.CountDevices.query(
      CountDevicesRequest.fromPartial({
        filter: '',
      }),
    ),
  );

  return <MainMetrics countQuery={countQuery} />;
}

describe('<MainMetrics />', () => {
  it('should render', async () => {
    render(
      <FakeContextProvider>
        <TestComponent />
      </FakeContextProvider>,
    );

    const total = screen.getByText('Total');
    expect(total).toBeVisible();
  });
});
