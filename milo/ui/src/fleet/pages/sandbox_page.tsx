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

import { Button } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useEffect } from 'react';
import * as v from 'valibot';

import { useAuthState } from '@/common/components/auth_state_provider';
import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { TrackLeafRoutePageView } from '@/generic_libs/components/google_analytics';
import { ListMachinesRequest } from '@/proto/go.chromium.org/infra/unifiedfleet/api/v1/rpc/fleet.pb';

import { makeMlOption, MLFilter, MLOption } from '../components/new_filter';
import { MLFilterDatesOption } from '../components/new_filter/ml_filter_dates_option';
import { MLFilterStringsOption } from '../components/new_filter/ml_filter_strings_option';
import {
  dateFilterDataParser,
  stringifyFilters,
  useFilters,
} from '../components/new_filter/use_filters';
import { useUfsClient } from '../hooks/prpc_clients';
import { FleetHelmet } from '../layouts/fleet_helmet';
import { fuzzySubstring } from '../utils/fuzzy_sort';
import { requestSurvey } from '../utils/survey';

export const SandboxPage = () => {
  const authState = useAuthState();

  // See go/luci-ui-rpc-tutorial for more info on how to make pRPC requests.
  const ufsClient = useUfsClient();

  const machines = useQuery({
    ...ufsClient.ListMachines.query(
      ListMachinesRequest.fromPartial({
        pageSize: 10,
      }),
    ),
    refetchInterval: 60000,
  });

  const [filters] = useFilters(
    v.fallback(
      v.object({
        option1: v.fallback(v.set(v.string()), new Set<string>()),
        option2: v.optional(dateFilterDataParser),
      }),
      {
        option1: new Set<string>(),
      },
    ),
  );

  useEffect(() => {
    if (filters.success)
      console.log('stringifyFilters', stringifyFilters(filters.output));
  }, [filters]);

  if (!filters.success) {
    return <>ERRROR WITHT FITLTERS {v.summarize(filters.issues)}</>;
  }

  const filterOptions: MLOption[] = [
    MLFilterStringsOption({
      label: 'Strings option',
      value: 'option1',
      options: [
        { label: 'Option 1', value: 'option1' },
        { label: 'Option 2', value: 'option2' },
      ],
    }),
    MLFilterDatesOption({
      label: 'Dates option',
      value: 'option2',
      options: [
        { label: 'Option 1', value: 'option1' },
        { label: 'Option 2', value: 'option2' },
      ],
      filters: filters.output.option2,
    }),
    makeMlOption({
      label: 'My custom filter',
      value: 'customFilter',
      getSearchScore: (sq) => {
        const [score, matches] = fuzzySubstring(sq, 'My custom filter');
        return { score, matches };
      },
      componentProps: {},
      component: () => <div>This is cool</div>,
      // This does not type check:
      // component: (_: { componentProps: { customProp: string } }) => (
      //   <div>This is cool</div>
      // ),
    }),
  ];

  return (
    <>
      Welcome. This is a sandbox page with experiments and tools for developers
      of the Fleet Console to use for testing the functionality of the Fleet
      Console UI.
      <p>
        Logged in as: <b>{authState.identity}</b>
      </p>
      <h2>Test Survey</h2>
      <div>option1: {Array.from(filters.output.option1).join(', ')}</div>
      <div>
        option2: {JSON.stringify(filters.output.option2?.min)} -{' '}
        {JSON.stringify(filters.output.option2?.max)}
      </div>
      <div>
        <MLFilter isLoading={false} options={filterOptions} />
      </div>
      <Button
        onClick={() => requestSurvey(SETTINGS.fleetConsole.hats, authState)}
      >
        Test Survey
      </Button>
      <h2>Sample: UFS ListMachinesRequest</h2>
      <pre style={{ maxHeight: '300px', maxWidth: '100%', overflow: 'scroll' }}>
        {JSON.stringify(machines, null, 2)}
      </pre>
    </>
  );
};

export function Component() {
  return (
    <TrackLeafRoutePageView contentGroup="fleet-console-sandbox">
      <FleetHelmet pageTitle="Sandbox" />
      <RecoverableErrorBoundary
        // See the documentation for `<LoginPage />` for why we handle error
        // this way.
        key="fleet-sandbox-page"
      >
        <SandboxPage />
      </RecoverableErrorBoundary>
    </TrackLeafRoutePageView>
  );
}
