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

import { RegressionRow } from './regression_row';

export interface Regression {
  readonly TestID: string;
  readonly VariantHash: string;
  readonly Variant: string;
  readonly Branch: string;
  readonly LowerBound99th: number;
  readonly UpperBound99th: number;
  readonly StartHour: string;
  readonly FailureRateBeforeChangepoint: number;
  readonly FailureRateAfterChangepoint: number;
  readonly CurrentFailureRate: number;
}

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

  return (
    <RegressionRow
      startTime={regressionGroup[0].StartHour}
      branchRef={regressionGroup[0].Branch}
      blamelist={`${regressionGroup[0].UpperBound99th}..${regressionGroup[0].LowerBound99th}`}
      total={regressionGroup.length}
      failureRates={{
        after: sumAfter / regressionGroup.length,
        before: sumBefore / regressionGroup.length,
        delta: (sumAfter - sumBefore) / regressionGroup.length,
      }}
      failureDelta={failureRateDelta}
      currentFailureRate={currentFailureRate}
      beforeFailureRate={beforeFailureRate}
      afterFailureRate={afterFailureRate}
      sampleTestId={regressionGroup[0].TestID}
    />
  );
}
