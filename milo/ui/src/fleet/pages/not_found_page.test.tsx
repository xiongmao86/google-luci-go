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

import { useAuthState } from '@/common/components/auth_state_provider';
import { FakeContextProvider } from '@/testing_tools/fakes/fake_context_provider';

import { PageNotFoundPage } from './not_found_page';

jest.mock('@/common/components/auth_state_provider');

describe('<PageNotFoundPage />', () => {
  beforeEach(() => {
    (useAuthState as jest.Mock).mockReturnValue({
      identity: 'anonymous:anonymous',
      picture: undefined,
    });
  });

  it('should render', async () => {
    render(
      <FakeContextProvider>
        <PageNotFoundPage />
      </FakeContextProvider>,
    );

    expect(screen.getByText(/Page not found/)).toBeVisible();
  });
});
