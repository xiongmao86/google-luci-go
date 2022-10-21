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
  render,
  screen,
} from '@testing-library/react';

import { TestVariantDetails } from '../model';

import TestVariantsTableRow from './test_variants_table_row';

describe('Test FailureTableRows component', () => {
  it('given a group without children', async () => {
    const testVariant: TestVariantDetails = {
      key: 'key',
      testId: 'testId',
      variant: { def: { 'keya': 'valuea', 'keyb': 'valueb' } },
      isBeingExonerated: true,
      runFlakyVerdicts1wd: 123,
      runFlakyVerdicts5wd: 456,
      recentVerdictsWithUnexpectedRuns: 789,
      recentVerdicts: 910,
    };
    render(
        <table>
          <tbody>
            <TestVariantsTableRow
              project='testproject'
              testVariant={testVariant}/>
          </tbody>
        </table>,
    );

    await screen.findByText(testVariant.testId);

    expect(screen.getByText('keya: valuea, keyb: valueb')).toBeInTheDocument();
    expect(screen.getByText('123')).toBeInTheDocument();
    expect(screen.getByText('456')).toBeInTheDocument();
    expect(screen.getByText('789')).toBeInTheDocument();
  });
});
