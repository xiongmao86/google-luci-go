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
import List from '@mui/material/List';

import { GroupsListItem } from './groups_list_item';

describe('<GroupsListItem />', () => {
  test('if groups name & description is displayed', async () => {
    const mockGroup = createMockAuthGroup('123');

    render(
      <FakeContextProvider>
        <List>
            <GroupsListItem group={mockGroup} />
        </List>
      </FakeContextProvider>,
    );

    await screen.findByTestId('groups_item_list_item_text');

    // Check name and description is displayed.
    const groupsListItem = screen.getByTestId('groups_item_list_item_text');
    expect(groupsListItem).toBeInTheDocument();
    console.log(groupsListItem.textContent);
    // Text content should include both name and description.
    let expectedText = mockGroup.name + mockGroup.description;
    expect(groupsListItem.textContent).toBe(expectedText);
  });
});
