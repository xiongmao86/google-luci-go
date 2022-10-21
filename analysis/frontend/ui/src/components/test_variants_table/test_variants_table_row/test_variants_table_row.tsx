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

import Link from '@mui/material/Link';
import TableCell from '@mui/material/TableCell';
import TableRow from '@mui/material/TableRow';

import {
  TestVariantDetails,
} from '@/components/test_variants_table/model';
import {
  testHistoryLink,
} from '@/tools/urlHandling/links';
import {
  variantAsPairs,
} from '@/services/shared_models';

interface Props {
  project: string;
  testVariant: TestVariantDetails;
}

const TestVariantsTableRow = ({
  project,
  testVariant,
}: Props) => {
  return (
    <TableRow>
      <TableCell
        data-testid="failures_table_group_cell"
      >
        <span>{testVariant.testId}</span><br/>
        <span>{variantAsPairs(testVariant.variant).map((vp) => vp.key + ': ' + vp.value).join(', ')}</span>
      </TableCell>
      <TableCell data-testid="failure_table_group_presubmitrejects">
        {testVariant.isBeingExonerated ? 'Yes' : 'No'}
      </TableCell>
      <TableCell className="number">{testVariant.runFlakyVerdicts1wd}</TableCell>
      <TableCell className="number">{testVariant.runFlakyVerdicts5wd}</TableCell>
      <TableCell className="number">{testVariant.recentVerdictsWithUnexpectedRuns}/{testVariant.recentVerdicts}</TableCell>
      <TableCell>
        <Link
          sx={{ display: 'inline-flex' }}
          aria-label='Test history link'
          href={testHistoryLink(project, testVariant.testId, testVariant.variant)}
          underline='hover'
          target="_blank">
            History
        </Link>
      </TableCell>
    </TableRow>
  );
};

export default TestVariantsTableRow;
