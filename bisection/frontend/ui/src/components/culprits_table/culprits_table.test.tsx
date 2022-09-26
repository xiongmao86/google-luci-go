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
import { render, screen } from '@testing-library/react';

import { CulpritsTable } from './culprits_table';

import { Culprit } from '../../services/luci_bisection';

describe('Test CulpritsTable component', () => {
  test('if culprits are displayed', async () => {
    let mockCulprits: Culprit[] = [
      {
        commit: {
          host: 'testHost',
          project: 'testProject',
          ref: 'test/ref/dev',
          id: 'abc123abc123',
          position: '307',
        },
        reviewTitle: 'Added new feature to improve testing',
        reviewUrl:
          'https://chromium-review.googlesource.com/placeholder/+/123456',
      },
      {
        commit: {
          host: 'testHost',
          project: 'testProject',
          ref: 'test/ref/dev',
          id: 'ghi789ghi789',
          position: '523',
        },
        reviewTitle: 'Added new feature to improve testing again',
        reviewUrl:
          'https://chromium-review.googlesource.com/placeholder/+/234567',
        culpritAction: [
          {
            actionType: 'BUG_COMMENTED',
            bugUrl: 'https://crbug.com/testProject/11223344',
          },
          {
            actionType: 'BUG_COMMENTED',
            bugUrl: 'https://buganizer.corp.google.com/99887766',
          },
        ],
      },
    ];

    render(<CulpritsTable culprits={mockCulprits} />);

    await screen.findByText('Culprit CL');

    expect(screen.queryAllByTestId('culprit_table_row')).toHaveLength(
      mockCulprits.length
    );
  });

  test('if an appropriate message is displayed for no culprits', async () => {
    render(<CulpritsTable culprits={[]} />);

    await screen.findByText('Culprit CL');

    expect(screen.queryAllByTestId('culprit_table_row')).toHaveLength(0);
    expect(screen.getByText('No culprit found')).toBeInTheDocument();
  });
});
