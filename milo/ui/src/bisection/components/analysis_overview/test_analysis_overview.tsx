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

import Link from '@mui/material/Link';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableContainer from '@mui/material/TableContainer';
import TableRow from '@mui/material/TableRow';
import Typography from '@mui/material/Typography';

import { PlainTable } from '@/bisection/components/plain_table/plain_table';
import { AnalysisStatusInfo } from '@/bisection/components/status_info/status_info';
import {
  EMPTY_LINK,
  ExternalLink,
  linkToBuilder,
  linkToCommit,
} from '@/bisection/tools/link_constructors';
import { getFormattedTimestamp } from '@/bisection/tools/timestamp_formatters';
import { TestAnalysis } from '@/common/services/luci_bisection';

import { nthsectionSuspectRange } from './analysis_overview';

function getSuspectRange(analysis: TestAnalysis): ExternalLink | null {
  if (analysis.culprit) {
    return linkToCommit(analysis.culprit.commit);
  }
  const link = nthsectionSuspectRange(analysis.nthSectionResult);
  return link;
}
interface Props {
  analysis: TestAnalysis;
}

export const TestAnalysisOverview = ({ analysis }: Props) => {
  let builderLink = EMPTY_LINK;
  if (analysis.builder) {
    builderLink = linkToBuilder(analysis.builder);
  }

  const suspectRange = getSuspectRange(analysis);
  return (
    <TableContainer>
      <PlainTable>
        <colgroup>
          <col style={{ width: '15%' }} />
          <col style={{ width: '35%' }} />
          <col style={{ width: '15%' }} />
          <col style={{ width: '35%' }} />
        </colgroup>
        <TableBody data-testid="analysis_overview_table_body">
          <TableRow>
            <TableCell variant="head">Analysis ID</TableCell>
            <TableCell>{analysis.analysisId}</TableCell>
          </TableRow>
          <TableRow>
            <TableCell variant="head">Created time</TableCell>
            <TableCell>{getFormattedTimestamp(analysis.createdTime)}</TableCell>
            <TableCell variant="head">Builder</TableCell>
            <TableCell>
              {analysis.builder && (
                <Link
                  href={builderLink.url}
                  target="_blank"
                  rel="noreferrer"
                  underline="always"
                >
                  {builderLink.linkText}
                </Link>
              )}
            </TableCell>
          </TableRow>
          <TableRow>
            <TableCell variant="head">End time</TableCell>
            <TableCell>{getFormattedTimestamp(analysis.endTime)}</TableCell>
            <TableCell variant="head">Failure type</TableCell>
            <TableCell>TEST</TableCell>
          </TableRow>
          <TableRow>
            <TableCell variant="head">Status</TableCell>
            <TableCell>
              <AnalysisStatusInfo status={analysis.status}></AnalysisStatusInfo>
              {/* TODO (nqmtuan): Currently, analyses are only canceled if
                  a later build is successful. If analyses are canceled for
                  other reasons, we will need to store the cancelation reason
                  in the backend and update the UI here to display it.*/}
              {analysis.runStatus === 'CANCELED' && (
                <Typography color="var(--greyed-out-text-color)">
                  (canceled because the builder started passing again)
                </Typography>
              )}
            </TableCell>
          </TableRow>
          <TableRow>
            <TableCell variant="head">Suspect range</TableCell>
            <TableCell>
              {suspectRange && (
                <span className="span-link">
                  <Link
                    data-testid="analysis_overview_suspect_range"
                    href={suspectRange.url}
                    target="_blank"
                    rel="noreferrer"
                    underline="always"
                  >
                    {suspectRange.linkText}
                  </Link>
                </span>
              )}
            </TableCell>
          </TableRow>
        </TableBody>
      </PlainTable>
    </TableContainer>
  );
};
