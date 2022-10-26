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

import dayjs from 'dayjs';
import { useState } from 'react';

import Accordion from '@mui/material/Accordion';
import AccordionSummary from '@mui/material/AccordionSummary';
import AccordionDetails from '@mui/material/AccordionDetails';
import Chip from '@mui/material/Chip';
import CloseIcon from '@mui/icons-material/Close';
import DoneIcon from '@mui/icons-material/Done';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import Typography from '@mui/material/Typography';
import Link from '@mui/material/Link';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TableRow from '@mui/material/TableRow';

import {
  isFailureCriteriaAlmostMet,
  isFailureCriteriaMet,
  isFlakyCriteriaAlmostMet,
  isFlakyCriteriaMet,
  ExoneratedTestVariant,
} from '@/components/exonerations_table/model/model';
import {
  invocationName,
  failureLink,
} from '@/tools/urlHandling/links';
import {
  TestVariantFailureRateAnalysisVerdictExample,
  TestVariantFailureRateAnalysisRecentVerdict,
} from '@/services/test_variants';
import CLList from '@/components/cl_list/cl_list';

interface Props {
  project: string;
  testVariant: ExoneratedTestVariant;
}

const ExonerationExplanationSection = ({
  testVariant,
}: Props) => {
  const defaultExpanded = (): string => {
    if (isFlakyCriteriaMet(testVariant) || isFlakyCriteriaAlmostMet(testVariant)) {
      return 'flaky';
    } else if (isFailureCriteriaAlmostMet(testVariant) || isFailureCriteriaMet(testVariant)) {
      return 'failure';
    }
    return '';
  };
  const [expanded, setExpanded] = useState(defaultExpanded());

  const handleFlakyExpandedChange = (_: React.SyntheticEvent<Element, Event>, isExpanded: boolean) => {
    setExpanded(isExpanded ? 'flaky' : '');
  };
  const handleFailureExpandedChange = (_: React.SyntheticEvent<Element, Event>, isExpanded: boolean) => {
    setExpanded(isExpanded ? 'failure' : '');
  };
  const flakyCriteriaMetLabel = (): string => {
    if (isFlakyCriteriaMet(testVariant)) {
      return 'Met';
    } else if (isFlakyCriteriaAlmostMet(testVariant)) {
      return 'Almost met';
    } else {
      return 'Not met';
    }
  };
  const flakyCriteriaMetColor = () => {
    if (isFlakyCriteriaMet(testVariant)) {
      return 'success';
    } else if (isFlakyCriteriaAlmostMet(testVariant)) {
      return 'warning';
    } else {
      return 'default';
    }
  };
  const failureCriteriaMetLabel = (): string => {
    if (isFailureCriteriaMet(testVariant)) {
      return 'Met';
    } else if (isFailureCriteriaAlmostMet(testVariant)) {
      return 'Almost met';
    } else {
      return 'Not met';
    }
  };
  const failureCriteriaMetColor = () => {
    if (isFailureCriteriaMet(testVariant)) {
      return 'success';
    } else if (isFailureCriteriaAlmostMet(testVariant)) {
      return 'warning';
    } else {
      return 'default';
    }
  };

  return (
    <>
      <Accordion expanded={expanded == 'flaky'} onChange={handleFlakyExpandedChange}>
        <AccordionSummary
          expandIcon={<ExpandMoreIcon />}
          data-testid='flaky_criteria_header'
        >
          <Typography variant="h5">
            Criteria: Run-flaky verdicts
            <Chip
              color={flakyCriteriaMetColor()}
              label={flakyCriteriaMetLabel()}
              data-testid='flaky_criteria_met_chip'
            />
          </Typography>
        </AccordionSummary>
        <AccordionDetails data-testid='flaky_criteria_details'>
          <Typography variant="h6">
            Purpose
          </Typography>
          <Typography paragraph>
            Exonerates test variants that are so flaky that (inexpensive) retries are no longer effective at mitigating failures.
          </Typography>
          <Typography variant="h6">
            Definition
          </Typography>
          <Typography component='div' paragraph>
            <Chip
              variant='outlined'
              color={testVariant.runFlakyVerdicts1wd >= 1 ? 'success' : 'default'}
              icon={testVariant.runFlakyVerdicts1wd >= 1 ? (<DoneIcon/>) : (<CloseIcon/>)}
              label={
                <>Run-flaky verdicts in the last weekday <strong data-testid='flaky_verdicts_1wd'>(current value: {testVariant.runFlakyVerdicts1wd})</strong> &gt;= 1</>
              }
            />&nbsp;AND&nbsp;
            <Chip
              variant='outlined'
              color={testVariant.runFlakyVerdicts5wd >= 3 ? 'success' : 'default'}
              icon={testVariant.runFlakyVerdicts5wd >= 3 ? (<DoneIcon/>) : (<CloseIcon/>)}
              label={
                <>Run-flaky verdicts in the last five weekdays <strong data-testid='flaky_verdicts_5wd'>(current value: {testVariant.runFlakyVerdicts5wd})</strong> &gt;= 3</>
              }
            />&nbsp;.
          </Typography>
          <Typography component='div'>
            Where:
            <ul>
              <li>
                <strong>Run-flaky verdicts</strong>: Verdict which required a step-level (i.e. swarming task-level) retry
                to obtain an expected result, filtered to at most one verdict per distinct changelist. These are verdicts
                for which inexpensive (in-step) retries were not effective.
              </li>
              <li>
                <strong>Weekday</strong>: An interval of at least 24 hours, which starts at a given time on a calendar weekday
                and ends at the same time on the following calendar weekday. Includes the intervening weekend (if any).
              </li>
            </ul>
          </Typography>
          <Typography variant="h6">
            Recent run-flaky verdicts
          </Typography>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Invocation</TableCell>
                <TableCell>Changelist and patchset</TableCell>
                <TableCell>Timestamp</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {testVariant.runFlakyVerdictExamples.map((verdict :TestVariantFailureRateAnalysisVerdictExample, i: number) => {
                return (
                  <TableRow key={i.toString()}>
                    <TableCell>
                      <Link
                        aria-label="invocation id"
                        sx={{ mr: 2 }}
                        href={failureLink(verdict.ingestedInvocationId, testVariant.testId)}
                        target="_blank"
                      >
                        {invocationName(verdict.ingestedInvocationId)}
                      </Link>
                    </TableCell>
                    <TableCell>
                      <CLList changelists={verdict.changelists || []}></CLList>
                    </TableCell>
                    <TableCell>
                      {dayjs(verdict.partitionTime).fromNow()}
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </AccordionDetails>
      </Accordion>
      <Accordion expanded={expanded == 'failure'} onChange={handleFailureExpandedChange}>
        <AccordionSummary
          expandIcon={<ExpandMoreIcon />}
          data-testid='failure_criteria_header'
        >
          <Typography variant="h5">
            Criteria: Recent verdicts with unexpected results
            <Chip
              color={failureCriteriaMetColor()}
              label={failureCriteriaMetLabel()}
              data-testid='failure_criteria_met_chip'
            />
          </Typography>
        </AccordionSummary>
        <AccordionDetails data-testid='failure_criteria_details'>
          <Typography variant="h6">
            Purpose
          </Typography>
          <Typography paragraph>
            Exonerates test variants with a high failure rate (from approximately 70% up to 100%), e.g. tests broken at tip-of-tree.
          </Typography>
          <Typography variant="h6">
            Definition
          </Typography>
          <Typography component='div' paragraph>
            <Chip
              variant='outlined'
              color={testVariant.recentVerdictsWithUnexpectedRuns >= 7 ? 'success' : 'default'}
              icon={testVariant.recentVerdictsWithUnexpectedRuns >= 7 ? (<DoneIcon/>) : (<CloseIcon/>)}
              label={
                <>Recent verdicts with unexpected runs <strong data-testid='unexpected_verdict_count'>(current value: {testVariant.recentVerdictsWithUnexpectedRuns})</strong> &gt;= 7</>
              }
            />&nbsp;.
          </Typography>
          <Typography component='div'>
            Where:
            <ul>
              <li><strong>Recent verdicts</strong>: The 10 most recent verdicts for the test variant, filtered to:
                <ul>
                  <li>at most one verdict per distinct changelist</li>
                  <li>exclude changelists generated by automation (e.g. autorollers)</li>
                </ul>
              </li>
              <li><strong>Unexpected test run</strong>: A swarming task for which all test results were unexpected (skips excluded).</li>
            </ul>
          </Typography>
          <Typography variant="h6">
            Recent verdicts
          </Typography>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Invocation</TableCell>
                <TableCell>Result</TableCell>
                <TableCell>Changelist and patchset</TableCell>
                <TableCell>Timestamp</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {testVariant.recentVerdicts.map((verdict :TestVariantFailureRateAnalysisRecentVerdict, i: number) => {
                return (
                  <TableRow key={i.toString()}>
                    <TableCell>
                      <Link
                        aria-label="invocation id"
                        sx={{ mr: 2 }}
                        href={failureLink(verdict.ingestedInvocationId, testVariant.testId)}
                        target="_blank"
                      >
                        {invocationName(verdict.ingestedInvocationId)}
                      </Link>
                    </TableCell>
                    <TableCell>
                      <Chip
                        color={verdict.hasUnexpectedRuns ? 'error' : 'success' }
                        variant='outlined'
                        size='small'
                        label={verdict.hasUnexpectedRuns ? 'Has unexpected run' : 'No unexpected run'}
                      />
                    </TableCell>
                    <TableCell>
                      <CLList changelists={verdict.changelists || []}></CLList>
                    </TableCell>
                    <TableCell>
                      {dayjs(verdict.partitionTime).fromNow()}
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </AccordionDetails>
      </Accordion>
    </>
  );
};

export default ExonerationExplanationSection;
