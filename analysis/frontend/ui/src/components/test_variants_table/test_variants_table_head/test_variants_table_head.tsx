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

import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TableRow from '@mui/material/TableRow';
import TableSortLabel from '@mui/material/TableSortLabel';

import HelpTooltip from '@/components/help_tooltip/help_tooltip';
import { MetricName } from '@/components/test_variants_table/model';

interface Props {
  toggleSort: (metric: MetricName) => void,
  sortMetric: MetricName,
  isAscending: boolean,
}

const TestVariantsTableHead = ({
  toggleSort,
  sortMetric,
  isAscending,
}: Props) => {
  return (
    <TableHead data-testid="test_variants_table_head">
      <TableRow>
        <TableCell></TableCell>
        <TableCell
          sortDirection={sortMetric === 'beingExonerated' ? (isAscending ? 'asc' : 'desc') : false}
          sx={{ cursor: 'pointer' }}>
          <TableSortLabel
            active={sortMetric === 'beingExonerated'}
            direction={isAscending ? 'asc' : 'desc'}
            onClick={() => toggleSort('beingExonerated')}>
              Is Being Exonerated <HelpTooltip text='Whether the test variant is currently being exonerated (ignored) by the commit queue.' />
          </TableSortLabel>
        </TableCell>
        <TableCell
          sortDirection={sortMetric === 'runFlaky1wd' ? (isAscending ? 'asc' : 'desc') : false}
          sx={{ cursor: 'pointer' }}>
          <TableSortLabel
            active={sortMetric === 'runFlaky1wd'}
            direction={isAscending ? 'asc' : 'desc'}
            onClick={() => toggleSort('runFlaky1wd')}>
              Run-flaky Verdicts (last 1 weekday)
          </TableSortLabel>
        </TableCell>
        <TableCell
          sortDirection={sortMetric === 'runFlaky5wd' ? (isAscending ? 'asc' : 'desc') : false}
          sx={{ cursor: 'pointer' }}>
          <TableSortLabel
            active={sortMetric === 'runFlaky5wd'}
            direction={isAscending ? 'asc' : 'desc'}
            onClick={() => toggleSort('runFlaky5wd')}>
              Run-flaky Verdicts (last 5 weekdays)
          </TableSortLabel>
        </TableCell>
        <TableCell
          sortDirection={sortMetric === 'recentUnexpectedRuns' ? (isAscending ? 'asc' : 'desc') : false}
          sx={{ cursor: 'pointer' }}>
          <TableSortLabel
            active={sortMetric === 'recentUnexpectedRuns'}
            direction={isAscending ? 'asc' : 'desc'}
            onClick={() => toggleSort('recentUnexpectedRuns')}>
              Recent Unexpected Verdicts
          </TableSortLabel>
        </TableCell>
        <TableCell>
          History
        </TableCell>
      </TableRow>
    </TableHead>
  );
};

export default TestVariantsTableHead;
