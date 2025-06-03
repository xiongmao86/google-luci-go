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

import { Box, CircularProgress, Paper, Typography } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useMemo } from 'react';

import { useResultDbClient } from '@/common/hooks/prpc_clients';
import {
  getStatusStyle,
  StatusStyle,
  VARIANT_STATUS_TO_SEMANTIC_STATUS,
} from '@/common/styles/status_styles';
import {
  Invocation,
  Invocation_State,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/invocation.pb';
import { QueryTestResultStatisticsRequest } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/resultdb.pb';
import { TestVariant } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_variant.pb';
import { TestVerdict_Status } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_verdict.pb';

const TEST_VARIANT_STATUS_MAP: Readonly<Record<string, { label: string }>> = {
  [TestVerdict_Status.FAILED]: { label: 'Failed' },
  [TestVerdict_Status.FLAKY]: { label: 'Flaky' },
  [TestVerdict_Status.EXECUTION_ERRORED]: { label: 'Execution Errored' },
  [TestVerdict_Status.PASSED]: { label: 'Passed' },
  [TestVerdict_Status.SKIPPED]: { label: 'Skipped' },
  [TestVerdict_Status.PRECLUDED]: { label: 'Precluded' },
};

interface InvocationSummaryProps {
  invocation: Invocation;
  testVariants: readonly TestVariant[] | undefined;
  isLoadingTestVariants: boolean;
}

/**
 * Renders a summary of test variant counts by status for an invocation.
 * It fetches test variant counts and displays them in themed boxes.
 */
export function InvocationCounts({
  invocation,
  testVariants,
  isLoadingTestVariants,
}: InvocationSummaryProps) {
  const resultDbClient = useResultDbClient();

  const { data: stats, isPending: isPendingStats } = useQuery({
    ...resultDbClient.QueryTestResultStatistics.query(
      QueryTestResultStatisticsRequest.fromPartial({
        invocations: invocation ? [invocation.name] : [],
      }),
    ),
    staleTime:
      invocation.state === Invocation_State.FINALIZED ? 0 : 5 * 60 * 1000,
  });

  const statusCounts = useMemo(() => {
    const counts: Record<string, number> = {};
    if (!testVariants) {
      return counts;
    }
    for (const variant of testVariants) {
      counts[variant.statusV2] = (counts[variant.statusV2] || 0) + 1;
    }
    return counts;
  }, [testVariants]);

  if (isLoadingTestVariants || isPendingStats) {
    return (
      <CircularProgress size={24} sx={{ display: 'block', margin: 'auto' }} />
    );
  }

  return (
    <Box
      sx={{
        display: 'flex',
        gap: 1.5,
        flexWrap: 'wrap',
        alignItems: 'center',
      }}
    >
      {Object.entries(TEST_VARIANT_STATUS_MAP).map(([status, { label }]) => {
        const count = statusCounts[status] || 0;
        if (count === 0) return null;

        const semanticStatus = VARIANT_STATUS_TO_SEMANTIC_STATUS[status];
        const styles = getStatusStyle(semanticStatus);

        return (
          <ResultCountBox
            key={status}
            style={styles}
            label={label}
            count={'' + count}
          />
        );
      })}
      <Box sx={{ width: '32px' }} />
      <ResultCountBox
        style={getStatusStyle('info')}
        label="Total Results"
        count={stats?.totalTestResults || 'Loading...'}
      />
    </Box>
  );
}

interface ResultCountBoxProps {
  label: string;
  count: string;
  style: StatusStyle;
}

function ResultCountBox({ label, count, style }: ResultCountBoxProps) {
  const Icon = style.icon;
  return (
    <Paper
      variant="outlined"
      sx={{
        p: 1,
        backgroundColor: style.backgroundColor,
        borderColor: style.borderColor,
      }}
    >
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
        {Icon && (
          <Icon
            sx={{
              fontSize: '18px',
              color: style.onBackgroundColor,
            }}
          />
        )}
        <Typography
          variant="body2"
          sx={{
            color: style.onBackgroundColor,
            whiteSpace: 'nowrap',
          }}
        >
          {label}: {count === undefined ? 'Loading...' : count}
        </Typography>
      </Box>
    </Paper>
  );
}
