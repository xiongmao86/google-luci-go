// Copyright 2025 The LUCI Authors.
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
import { Box } from '@mui/material';

import { SanitizedHtml } from '@/common/components/sanitized_html';
import {
  TestResult,
  TestResult_Status,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_result.pb';
import { TestResultBundle } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_variant.pb';
import { TestVariant } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_variant.pb';

interface FailureSummaryProps {
  testVariant?: TestVariant;
}

export function FailureSummary({ testVariant }: FailureSummaryProps) {
  if (testVariant === undefined) {
    return <Box>No summary to display.</Box>;
  }

  const resultsBundle = testVariant.results as TestResultBundle[];
  const results: TestResult[] = resultsBundle
    .filter((resultsBundle) => resultsBundle.result !== undefined)
    .map((resultsBundle) => resultsBundle.result!);
  if (!results) {
    return <Box sx={{ p: 0 }}>No summary to display.</Box>;
  }
  const statusPriorityMap = {
    [TestResult_Status.FAILED]: 0,
    [TestResult_Status.SKIPPED]: 1,
    [TestResult_Status.EXECUTION_ERRORED]: 2,
    [TestResult_Status.PASSED]: 3,
    [TestResult_Status.PRECLUDED]: 4,
    [TestResult_Status.STATUS_UNSPECIFIED]: 5,
  };

  results.sort((a, b) => {
    return statusPriorityMap[a.statusV2] - statusPriorityMap[b.statusV2];
  });

  const resultToDisplay = results[0];
  // Show in priority of failure or skipped reason -> stack trace -> summary_html.
  if (
    resultToDisplay.statusV2 === TestResult_Status.FAILED &&
    resultToDisplay.failureReason !== undefined
  ) {
    if (resultToDisplay.failureReason.primaryErrorMessage) {
      return <Box>{resultToDisplay.failureReason.primaryErrorMessage}</Box>;
    }
    // If no error message, show earliest stack trace.
    else if (resultToDisplay.failureReason.errors) {
      return <Box>{resultToDisplay.failureReason.errors[0].message}</Box>;
    }
  } else if (
    resultToDisplay.statusV2 === TestResult_Status.SKIPPED &&
    resultToDisplay.skippedReason !== undefined
  ) {
    return <Box>{resultToDisplay.skippedReason.reasonMessage}</Box>;
  } else if (resultToDisplay.summaryHtml) {
    // If none of the above, display summary_html.
    return (
      <Box>
        <SanitizedHtml html={resultToDisplay.summaryHtml} />
      </Box>
    );
  } else {
    return <Box> No summary to display.</Box>;
  }
}
