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

import { render, screen } from '@testing-library/react';

import { createMockAuthGroup } from '@/authdb/testing_tools/mocks/authdb_mock';
import { FakeContextProvider } from '@/testing_tools/fakes/fake_context_provider';
import { GroupsList } from './groups_list';


describe('<GroupsList />', () => {
  test('if groups list are displayed', async () => {
    const mockGroupList = [
        createMockAuthGroup('123'),
        createMockAuthGroup('124'),
        createMockAuthGroup('125'),
    ];

    render(
      <FakeContextProvider>
            <GroupsList />
      </FakeContextProvider>,
    );

    await screen.findByTestId('groups-list-list');
  });
});
