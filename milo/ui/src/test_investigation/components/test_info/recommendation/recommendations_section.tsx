// src/test_investigation/components/test_info/recommendation/recommendations_section.tsx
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

import { Box, Card, Divider, Typography } from '@mui/material';
import { DateTime } from 'luxon';
import { useMemo } from 'react'; // Added useMemo for lastUpdateTime calculation

import { displayApproxDuartion } from '@/common/tools/time_utils/time_utils'; // Import common util
import { useInvocation } from '@/test_investigation/context';
// Removed: import { formatDurationSince } from '@/test_investigation/utils/test_info_utils';

import { useAssociatedBugs } from '../context';

import { AnalysisSubsection } from './analysis_subsection';
import { NextStepsSubsection } from './next_steps_subsection';

// Helper to convert ISO string to Luxon DateTime (can be shared or local)
// Assuming proto timestamps are ISO strings here.
function isoStringToLuxonDateTime(isoString?: string): DateTime | undefined {
  if (!isoString) return undefined;
  const dt = DateTime.fromISO(isoString, { zone: 'utc' }); // Assume UTC
  return dt.isValid ? dt : undefined;
}

export function RecommendationsSection() {
  const invocation = useInvocation();
  const associatedBugs = useAssociatedBugs();

  const recommendationCount = associatedBugs?.length || 0; // Ensure associatedBugs is checked

  const lastUpdateTime = useMemo(() => {
    if (!invocation?.finalizeTime) {
      return 'N/A';
    }
    const finalizeDt = isoStringToLuxonDateTime(invocation.finalizeTime);
    const nowDt = DateTime.now(); // Represents "current time" for "ago" calculation

    if (finalizeDt && finalizeDt.isValid && nowDt.isValid) {
      const duration = nowDt.diff(finalizeDt);
      const approxText = displayApproxDuartion(duration);
      if (approxText && approxText !== 'N/A') {
        return `${approxText} ago`;
      }
    }
    return 'N/A'; // Fallback if date parsing or formatting fails
  }, [invocation?.finalizeTime]);

  return (
    <Box sx={{ flex: { md: 2 } }}>
      <Card
        sx={{
          display: 'flex',
          flexDirection: 'column',
          gap: 2,
          p: 2,
          height: '100%',
        }}
      >
        <Box
          sx={{
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
          }}
        >
          <Typography variant="h6" component="div">
            Recommendation ({recommendationCount})
          </Typography>
          <Typography variant="caption" color="text.secondary">
            Last update: {lastUpdateTime}
          </Typography>
        </Box>
        <Divider sx={{ mb: 0 }} />
        <Box
          sx={{
            display: 'flex',
            flexDirection: { xs: 'column', sm: 'row' },
            gap: { xs: 2, sm: 3 },
            flexGrow: 1,
          }}
        >
          {/* AnalysisSubsection now fetches its own data from context */}
          <AnalysisSubsection />
          {/* NextStepsSubsection likely also uses context (useAssociatedBugs is already used here) */}
          <NextStepsSubsection />
        </Box>
      </Card>
    </Box>
  );
}
