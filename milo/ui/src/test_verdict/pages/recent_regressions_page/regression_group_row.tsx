// Copyright 2024 The LUCI Authors.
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

import { Link, TableCell, TableRow } from '@mui/material';
import { DateTime } from 'luxon';

import { Timestamp } from '@/common/components/timestamp';
import { SHORT_TIME_FORMAT } from '@/common/tools/time_utils';

import { Regression } from './common';
import { CommonTestIdPrefix } from './common_test_id_prefix';
import { FailureRatePieChart } from './failure_rate_pie_chart';

export interface RegressionGroupRowProps {
  readonly regressionGroup: readonly Regression[];
}

export function RegressionGroupRow({
  regressionGroup,
}: RegressionGroupRowProps) {
  let sumAfter = 0;
  let sumBefore = 0;
  const failureRateDelta = {
    large: 0,
    medium: 0,
    small: 0,
  };
  const currentFailureRate = {
    large: 0,
    medium: 0,
    small: 0,
  };
  const beforeFailureRate = {
    large: 0,
    medium: 0,
    small: 0,
  };
  const afterFailureRate = {
    large: 0,
    medium: 0,
    small: 0,
  };
  for (const regression of regressionGroup) {
    sumAfter += regression.FailureRateAfterChangepoint;
    sumBefore += regression.FailureRateBeforeChangepoint;
    const delta =
      regression.FailureRateAfterChangepoint -
      regression.FailureRateBeforeChangepoint;
    if (delta > 0.5) {
      failureRateDelta.large += 1;
    } else if (delta >= 0.2) {
      failureRateDelta.medium += 1;
    } else {
      failureRateDelta.small += 1;
    }

    if (regression.CurrentFailureRate > 0.95) {
      currentFailureRate.large += 1;
    } else if (regression.CurrentFailureRate >= 0.05) {
      currentFailureRate.medium += 1;
    } else {
      currentFailureRate.small += 1;
    }

    if (regression.FailureRateAfterChangepoint > 0.95) {
      afterFailureRate.large += 1;
    } else if (regression.FailureRateAfterChangepoint >= 0.05) {
      afterFailureRate.medium += 1;
    } else {
      afterFailureRate.small += 1;
    }
    if (regression.FailureRateBeforeChangepoint > 0.95) {
      beforeFailureRate.large += 1;
    } else if (regression.FailureRateBeforeChangepoint >= 0.05) {
      beforeFailureRate.medium += 1;
    } else {
      beforeFailureRate.small += 1;
    }
  }
  const failureRates = {
    after: sumAfter / regressionGroup.length,
    before: sumBefore / regressionGroup.length,
    delta: (sumAfter - sumBefore) / regressionGroup.length,
  };
  let deltaColor = 'var(--success-color)';
  if (failureRates.delta >= 0.2) {
    deltaColor = 'var(--warning-color)';
  }
  if (failureRates.delta > 0.5) {
    deltaColor = 'var(--failure-color)';
  }

  return (
    <TableRow>
      <TableCell>
        <Timestamp
          format={SHORT_TIME_FORMAT}
          datetime={DateTime.fromISO(regressionGroup[0].StartHour)}
        />
      </TableCell>
      <TableCell>
        <Link>
          {regressionGroup[0].UpperBound99th}..
          {regressionGroup[0].LowerBound99th}
        </Link>{' '}
        (
        {regressionGroup[0].UpperBound99th -
          regressionGroup[0].LowerBound99th +
          1}{' '}
        CLs)
      </TableCell>
      <TableCell align="center">
        {Math.round(failureRates.before * 100)}%
      </TableCell>
      <TableCell align="center">
        {Math.round(failureRates.after * 100)}%
      </TableCell>
      <TableCell align="center" css={{ color: deltaColor }}>
        {Math.round(failureRates.delta * 100)}%
      </TableCell>
      <TableCell align="center">
        {failureRateDelta.large ? failureRateDelta.large : ''}
      </TableCell>
      <TableCell align="center">
        {failureRateDelta.medium ? failureRateDelta.medium : ''}
      </TableCell>
      <TableCell align="center">
        {failureRateDelta.small ? failureRateDelta.small : ''}
      </TableCell>

      <TableCell align="center" sx={{ padding: 0 }}>
        <FailureRatePieChart
          label="The test variants broken down by their failure rate before
                the changepoint"
          failingTVCount={beforeFailureRate.large}
          mixedTVCount={beforeFailureRate.medium}
          passingTVCount={beforeFailureRate.small}
        />
      </TableCell>
      <TableCell align="center" sx={{ padding: 0 }}>
        <FailureRatePieChart
          label="The test variants broken down by their failure rate after
                the changepoint"
          failingTVCount={afterFailureRate.large}
          mixedTVCount={afterFailureRate.medium}
          passingTVCount={afterFailureRate.small}
        />
      </TableCell>
      <TableCell align="center" sx={{ padding: 0 }}>
        <FailureRatePieChart
          label="The test variants broken down by their failure rate in their latest
                segments"
          failingTVCount={currentFailureRate.large}
          mixedTVCount={currentFailureRate.medium}
          passingTVCount={currentFailureRate.small}
        />
      </TableCell>

      <TableCell>
        <Link>history</Link>
      </TableCell>
      <TableCell>
        <CommonTestIdPrefix regressionGroup={regressionGroup} />
      </TableCell>
    </TableRow>
  );
}
