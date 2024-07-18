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

import { act } from 'react';
import { render, screen } from '@testing-library/react';
import { FakeContextProvider } from '@/testing_tools/fakes/fake_context_provider';
import List from '@mui/material/List';
import { GroupsFormNew } from './groups_form_new';

describe('<GroupsFormNew />', () => {
  test('if group name, desciption, owners, members, globs, subgroups textarea are displayed', async () => {

    render(
      <FakeContextProvider>
        <List>
            <GroupsFormNew/>
        </List>
      </FakeContextProvider>,
    );

    await screen.findByTestId('groups-form-new');
    expect(screen.getByTestId('name-textarea')).toBeInTheDocument();
    expect(screen.getByTestId('owners-textarea')).toBeInTheDocument();
    expect(screen.getByTestId('description-textarea')).toBeInTheDocument();
    expect(screen.getByTestId('members-textarea')).toBeInTheDocument();
    expect(screen.getByTestId('globs-textarea')).toBeInTheDocument();
    expect(screen.getByTestId('subgroups-textarea')).toBeInTheDocument();
  });

  test('alert is shown if creating group with field still in edit mode', async () => {

    render(
      <FakeContextProvider>
        <List>
            <GroupsFormNew/>
        </List>
      </FakeContextProvider>,
    );

    await screen.findByTestId('groups-form-new');
    const createButton = screen.getByTestId('create-button')
    act(() => createButton.click());
    await screen.findByRole('alert');
    expect(screen.getByText('Confirm all fields before creating group.')).toBeInTheDocument();
  });
});
