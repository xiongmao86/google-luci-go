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

import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import Accordion from '@mui/material/Accordion';
import AccordionDetails from '@mui/material/AccordionDetails';
import AccordionSummary from '@mui/material/AccordionSummary';
import Chip from '@mui/material/Chip';
import Divider from '@mui/material/Divider';
import Grid from '@mui/material/Grid';
import Link from '@mui/material/Link';
import Typography from '@mui/material/Typography';
import { Duration } from 'luxon';
import { useState } from 'react';

import { TestResult, parseTestResultName } from '@/common/services/resultdb';
import {
  displayCompactDuration,
  parseProtoDuration,
} from '@/common/tools/time_utils';

interface ResultDurationProps {
  duration: string;
}

function ResultDuration({ duration }: ResultDurationProps) {
  const [durationString, _] = displayCompactDuration(
    Duration.fromMillis(parseProtoDuration(duration)),
  );
  return <Chip label={durationString} />;
}

interface Props {
  result: TestResult;
}

export function ResultBasicInfo({ result }: Props) {
  const [expanded, setExpanded] = useState(true);
  const parsedResultName = parseTestResultName(result.name);
  const matchSwarming = parsedResultName.invocationId.match(
    /^task-(.+)-([0-9a-f]+)$/,
  );
  return (
    <Accordion
      variant="outlined"
      disableGutters
      expanded={expanded}
      onChange={() => setExpanded(!expanded)}
    >
      <AccordionSummary expandIcon={<ExpandMoreIcon />}>
        <Grid item container columnGap={1} alignItems="center">
          {expanded || !result.failureReason ? (
            <Typography>Details</Typography>
          ) : (
            <Grid
              className="failure-bg"
              item
              sx={{
                p: 1,
              }}
            >
              {result.failureReason.primaryErrorMessage}
            </Grid>
          )}
        </Grid>
      </AccordionSummary>
      <AccordionDetails>
        <Grid container rowGap={2}>
          <Grid item container columnGap={1} alignItems="center">
            {result.duration && <ResultDuration duration={result.duration} />}
            {matchSwarming && (
              <>
                <Divider orientation="vertical" />
                Swarming Task:
                <Link
                  href={`https://${matchSwarming[1]}/task?id=${matchSwarming[2]}`}
                  target="_blank"
                >
                  {result.name}
                </Link>
              </>
            )}
          </Grid>
          {result.failureReason && (
            <Grid item container columnGap={1} alignItems="center">
              <Grid item>
                Failure reason (
                {/** TODO: b/309560827 add similar failures url. */}
                <Link href="#">similar failures</Link>
                ):
              </Grid>
              <Grid
                className="failure-bg"
                item
                sx={{
                  p: 1,
                }}
              >
                {result.failureReason.primaryErrorMessage}
              </Grid>
            </Grid>
          )}
          {/** TODO(b/308716449): Display related bugs. */}
          <Grid item container columnGap={1}>
            Related bugs:
            <Link href="#">b/123456789</Link>
            <Link href="#">b/123456789</Link>
            <Link href="#">b/123456789</Link>
          </Grid>
          {/** TODO(b/308716449): Display last successful patchset of the CL. */}
          <Grid item container columnGap={1}>
            Last successful CV run:
            <Link href="#">PATCHSET 3 - Attempt 2</Link>
          </Grid>
        </Grid>
      </AccordionDetails>
    </Accordion>
  );
}
