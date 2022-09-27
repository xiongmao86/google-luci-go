// Copyright 2022 The LUCI Authors.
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

import {
  fireEvent,
  screen,
} from '@testing-library/react';

import { renderWithRouter } from '@/testing_tools/libs/mock_router';

import UserActions from './user_actions';

describe('test UserActions component', () => {
  beforeAll(() => {
    window.loginUrl = '/login';
    window.logoutUrl = '/logout';
  });

  it('when logged in, should display user email and logout url', async () => {
    window.isAnonymous = false;
    window.email = 'test@google.com';
    window.avatar = '/example.png';
    window.fullName = 'Test Name';

    renderWithRouter(
        <UserActions />,
        '/someurl',
    );

    await screen.getByText(window.email);

    expect(screen.getByRole('img')).toHaveAttribute('src', window.avatar);
    expect(screen.getByRole('img')).toHaveAttribute('alt', window.fullName);
    expect(screen.getByTestId('useractions_logout')).toHaveAttribute('href', '/logout?r=%2Fsomeurl');
  });

  it('when logged in, clicking on email button then should display logout url', async () => {
    window.isAnonymous = false;
    window.email = 'test@google.com';
    window.avatar = '/example.png';
    window.fullName = 'Test Name';

    renderWithRouter(
        <UserActions />,
    );

    await screen.getByText(window.email);

    expect(screen.getByTestId('user-settings-menu')).not.toBeVisible();

    await fireEvent.click(screen.getByText(window.email));

    expect(screen.getByTestId('user-settings-menu')).toBeVisible();
  });

  it('when logged out, should show the login in button', async () => {
    window.isAnonymous = true;
    window.email = '';
    window.avatar = '';
    window.fullName = '';

    renderWithRouter(
        <UserActions />,
        '/someurl',
    );

    await screen.getByText('Log in');

    expect(screen.getByTestId('useractions_login')).toHaveAttribute('href', '/login?r=%2Fsomeurl');
  });
});
