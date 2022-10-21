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

import { identityFunction } from '@/testing_tools/functions';

import TestVariantsTableHead from './test_variants_table_head';

describe('Test FailureTableHead', () => {
  it('should display sortable table head', async () => {
    render(
        <table>
          <TestVariantsTableHead
            isAscending={false}
            toggleSort={identityFunction}
            sortMetric={'beingExonerated'}/>
        </table>,
    );

    await (screen.findByTestId('test_variants_table_head'));

    expect(screen.getByText('Is Being Exonerated')).toBeInTheDocument();
    expect(screen.getByText('Run-flaky Verdicts (last 1 weekday)')).toBeInTheDocument();
    expect(screen.getByText('Run-flaky Verdicts (last 5 weekdays)')).toBeInTheDocument();
    expect(screen.getByText('Recent Unexpected Verdicts')).toBeInTheDocument();
    expect(screen.getByText('History')).toBeInTheDocument();
  });
});
