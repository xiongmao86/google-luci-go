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

import CloseIcon from '@mui/icons-material/Close';
import DoneIcon from '@mui/icons-material/Done';
import Alert from '@mui/material/Alert';
import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Link from '@mui/material/Link';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TableRow from '@mui/material/TableRow';
import Typography from '@mui/material/Typography';

import {
  Criterium,
  PriorityCriteriaResult,
  PriorityRecommendation,
} from './priority_recommendation';

export function constructCriteriumLabel(c: Criterium) {
  return `${c.metricName} (${c.durationKey}) (value: ${c.actualValue}) > ${c.thresholdValue}`;
}

interface PriorityRowProps {
  priorityResult: PriorityCriteriaResult;
}

const PriorityRow = ({ priorityResult }: PriorityRowProps) => {
  let elements = [];

  // Construct the list of elements for each metric criterium, inserting an
  // element to display "OR" between criteria.
  for (let i = 0; i < priorityResult.criteria.length; i++) {
    const criterium = priorityResult.criteria[i];
    const criteriumElement = (
      <div key={`${priorityResult.priority}:${criterium.metricName}`}>
        <Chip
          variant="outlined"
          icon={criterium.satisfied ? (<DoneIcon />) : (<CloseIcon />)}
          color={criterium.satisfied ? "success" : "default"}
          label={constructCriteriumLabel(criterium)} />
      </div>
    );
    elements.push(criteriumElement);
    if (i < priorityResult.criteria.length - 1) {
      elements.push(
        <p key={`${priorityResult.priority}_${criterium.metricName}_OR`}>
          OR
        </p>
      );
    }
  }

  return (
    <TableRow data-testid="priority-explanation-table-row">
      <TableCell>
        {priorityResult.priority}
      </TableCell>
      <TableCell>
        {elements}
      </TableCell>
      <TableCell data-testid="priority-explanation-table-row-verdict">
        {priorityResult.satisfied ?
          <Typography display="flex">
            <DoneIcon color="success" sx={{ marginRight: "0.5rem" }} />
            Yes
          </Typography> :
          <Typography display="flex">
            <CloseIcon color="error" sx={{ marginRight: "0.5rem" }} />
            No
          </Typography>
        }
      </TableCell>
    </TableRow>
  )
}

interface Props {
  recommendation: PriorityRecommendation;
}

export const PriorityExplanationSection = ({ recommendation }: Props) => {
  return (
    <main data-testid="priority-explanation-section">
      <Typography>
        To get the bug priority recommendation, impact metrics are calculated and compared to the bug priority thresholds set in the project config. For simplicity, hysteresis has not been considered in this recommendation.
      </Typography>
      <Typography paddingTop={1} paddingBottom={3}>
        See <Link
          href="http://goto.google.com/luci-analysis-bug-management"
          target="_blank"
          rel="noreferrer"
          underline="always">go/luci-analysis-bug-management</Link> for more information.
      </Typography>
      {recommendation.justification.length > 0 ?
        <>
          <Table
            size="small"
            data-testid="priority-explanation-table">
            <TableHead>
              <TableRow>
                <TableCell>Priority</TableCell>
                <TableCell>Criteria</TableCell>
                <TableCell>Satisfied?</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {recommendation.justification.map((result) =>
                <PriorityRow
                  key={result.priority}
                  priorityResult={result}></PriorityRow>
              )}
            </TableBody>
          </Table>
          {!recommendation.recommendation && (
            <Box paddingTop={3}>
              <Alert severity="info">
                A priority has not been recommended because no priority's criteria has been satisfied. Note: higher priorities can only be reached if the thresholds for all lower priorities have also been met.
              </Alert>
            </Box>
          )}
        </> :
        <Box paddingTop={3}>
          <Alert severity="warning">
            A priority has not been recommended because the project configuration does not have priority thresholds specified.
          </Alert>
        </Box>
      }
      <Typography paddingTop={3}>
        You can modify the priority criteria by updating the <Link
          href="http://goto.google.com/luci-analysis-setup"
          target="_blank"
          rel="noreferrer"
          underline="always">project config</Link>.
      </Typography>
    </main>
  );
}
