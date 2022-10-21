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

import { QueryClusterFailuresResponse } from '@/services/cluster';
import { TestVariantFailureRateAnalysis } from '@/services/test_variants';
import { Variant } from '@/services/shared_models';

// Metrics that can be used for sorting FailureGroups.
// Each value is a property of FailureGroup.
export type MetricName = 'beingExonerated' | 'runFlaky1wd' | 'runFlaky5wd' | 'recentUnexpectedRuns';

interface TestVariantWithCount {
  testId: string;
  variant?: Variant;
  exoneratedCount: number;
}

export interface TestVariantDetails {
  // A unique key for the test variant.
  key: string;
  testId: string;
  variant?: Variant;
  isBeingExonerated: boolean;
  runFlakyVerdicts1wd: number;
  runFlakyVerdicts5wd: number;
  recentVerdictsWithUnexpectedRuns: number;
  recentVerdicts: number;
  // source: TestVariantFailureRateAnalysis;
}

const testVariantKey = (testId: string, variant?: Variant): string => {
  if (!variant) {
    variant = { def: {} };
  }
  const keyValues: string[] = [];
  for (const key in variant.def) {
    if (!Object.prototype.hasOwnProperty.call(variant.def, key)) {
      continue;
    }
    const value = variant.def[key] || '';
    keyValues.push(encodeURIComponent(key) + '=' + encodeURIComponent(value));
  }
  keyValues.sort();
  return encodeURI(testId) + '/' + keyValues.join('/');
};

export const testVariantsByExonerations = (failures: QueryClusterFailuresResponse): TestVariantWithCount[] => {
  const fs = failures.failures || [];
  const tvs : Map<string, TestVariantWithCount> = new Map<string, TestVariantWithCount>();

  fs.forEach((f) => {
    const key = testVariantKey(f.testId, f.variant);
    let tv = tvs.get(key);
    if (!tv) {
      tv = {
        testId: f.testId,
        variant: f.variant,
        exoneratedCount: 0,
      };
    }
    if (f.exonerations !== undefined &&
        f.exonerations.findIndex((e) => e.reason == 'OCCURS_ON_OTHER_CLS') >= 0) {
      tv.exoneratedCount += f.count;
    }
    tvs.set(key, tv);
  });

  const result: TestVariantWithCount[] = [];
  tvs.forEach((tv) => {
    result.push(tv);
  });
  // Sort in descending order.
  result.sort((a, b) => b.exoneratedCount - a.exoneratedCount);
  return result;
};

export const testVariantFromAnalysis = (tv: TestVariantFailureRateAnalysis): TestVariantDetails => {
  let runFlakyVerdicts1wd = 0;
  let runFlakyVerdicts5wd = 0;
  tv.intervalStats.forEach((i) => {
    if (i.intervalAge == 1) {
      runFlakyVerdicts1wd = i.totalRunFlakyVerdicts || 0;
    }
    if (i.intervalAge >= 1 && i.intervalAge <= 5) {
      runFlakyVerdicts5wd += i.totalRunFlakyVerdicts || 0;
    }
  });
  let recentVerdictsWithUnexpectedRuns = 0;
  let recentVerdicts = 0;
  tv.recentVerdicts?.forEach((v) => {
    if (v.hasUnexpectedRuns) {
      recentVerdictsWithUnexpectedRuns++;
    }
    recentVerdicts++;
  });

  return {
    key: testVariantKey(tv.testId, tv.variant),
    testId: tv.testId,
    variant: tv.variant,
    isBeingExonerated: (runFlakyVerdicts1wd >= 1 && runFlakyVerdicts5wd >= 3) || (recentVerdictsWithUnexpectedRuns >= 7),
    runFlakyVerdicts1wd: runFlakyVerdicts1wd,
    runFlakyVerdicts5wd: runFlakyVerdicts5wd,
    recentVerdictsWithUnexpectedRuns: recentVerdictsWithUnexpectedRuns,
    recentVerdicts: recentVerdicts,
    // source: tv,
  };
};
