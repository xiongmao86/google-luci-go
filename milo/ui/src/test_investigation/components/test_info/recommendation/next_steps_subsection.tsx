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

import BugReportIcon from '@mui/icons-material/BugReport';
import { Box, CircularProgress, Link, Typography } from '@mui/material';
import { useQuery } from '@tanstack/react-query';

import { StyledActionBlock } from '@/common/components/gm3_styled_components';
import { useTestVariantsClient } from '@/common/hooks/prpc_clients';
import { Sources } from '@/proto/go.chromium.org/luci/analysis/proto/v1/sources.pb';
import { QueryTestVariantStabilityRequest_TestVariantPosition } from '@/proto/go.chromium.org/luci/analysis/proto/v1/test_variants.pb';
import { TestVerdict_StatusOverride } from '@/proto/go.chromium.org/luci/analysis/proto/v1/test_verdict.pb';
import {
  useInvocation,
  useProject,
  useTestVariant,
} from '@/test_investigation/context';

import { useAssociatedBugs, useIsLoadingAssociatedBugs } from '../context';

import { isPresubmitRun } from './analysis_utils';

export function NextStepsSubsection() {
  const associatedBugs = useAssociatedBugs();
  const isLoadingAssociatedBugs = useIsLoadingAssociatedBugs();
  const testVariant = useTestVariant();
  const project = useProject();
  const client = useTestVariantsClient();
  const invocation = useInvocation();

  const testVariantReq =
    QueryTestVariantStabilityRequest_TestVariantPosition.fromPartial({
      testId: testVariant.testId,
      variant: {
        def: testVariant.variant?.def || {},
      },
      sources: Sources.fromPartial(invocation?.sourceSpec?.sources || {}),
    });
  const { data } = useQuery({
    ...client.QueryStability.query({
      project: project || '',
      testVariants: [testVariantReq],
    }),
  });

  const isExonerated =
    testVariant.statusOverride === TestVerdict_StatusOverride.EXONERATED;

  const isBroken = data?.testVariants[0]?.failureRate?.isMet || false;
  const isFlaky = data?.testVariants[0]?.flakeRate?.isMet || false;

  const getRecommendationText = () => {
    if (isExonerated) {
      return (
        <Box
          sx={{
            mb: 1.5,
            padding: 1,
            borderRadius: '8px',
            background: '#FFF',
            gap: '10px',
            display: 'flex',
            flexDirection: 'column',
          }}
        >
          <Typography
            variant="body2"
            color="success"
            sx={{
              fontWeight: 'bold',
            }}
          >
            No investigation needed about this failure now.
          </Typography>
          <Typography variant="body2">Test has been exonerated.</Typography>
        </Box>
      );
    }
    if (isBroken || isFlaky) {
      const explanation = `This test failure appears to be ${isBroken ? 'broken' : 'flaky'} due to other code submitted to
          ${isPresubmitRun(invocation) ? 'presubmit' : 'postsubmit'}.`;
      return (
        <Box
          sx={{
            mb: 1.5,
            padding: 1,
            borderRadius: '8px',
            background: '#FFF',
            gap: '10px',
            display: 'flex',
            flexDirection: 'column',
          }}
        >
          <Typography
            variant="body2"
            color="warning"
            sx={{ fontWeight: 'bold' }}
          >
            Try contacting someone or try again later.
          </Typography>
          <Typography variant="body2">{explanation}</Typography>
        </Box>
      );
    }
    return <></>;
  };

  return (
    <Box
      sx={{
        flex: 1,
        padding: 2,
        borderRadius: '8px',
        background: 'var(--blue-50, #E8F0FE)',
      }}
    >
      {getRecommendationText()}
      {associatedBugs && associatedBugs.length > 0 ? (
        associatedBugs.map((bug) => (
          <StyledActionBlock
            severity="info"
            key={`track-${bug.system}-${bug.id}`}
            sx={{ mb: 1.5 }}
          >
            <BugReportIcon sx={{ mr: 1 }} />
            <Typography variant="body2">
              <Link
                href={bug.url || `https://${bug.system}.com/${bug.id}`}
                target="_blank"
                rel="noopener noreferrer"
              >
                Track {bug.linkText || `${bug.system}/${bug.id}`}
              </Link>
            </Typography>
          </StyledActionBlock>
        ))
      ) : isLoadingAssociatedBugs ? (
        <CircularProgress />
      ) : (
        <Typography
          variant="body2"
          color="text.secondary"
          sx={{ mb: 1.5, padding: 1, borderRadius: '8px', background: '#FFF' }}
        >
          No associated bugs found for next steps.
        </Typography>
      )}
    </Box>
  );
}
