// src/test_investigation/components/test_info/recommendation/analysis_subsection.tsx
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

import InfoOutlinedIcon from '@mui/icons-material/InfoOutlined';
import { Box, Link, Typography } from '@mui/material';
import { DateTime } from 'luxon';
import React, { createElement, useMemo } from 'react';

// Icons for AnalysisItem

import {
  SemanticStatusType,
  getStatusStyle,
} from '@/common/styles/status_styles';
import {
  displayApproxDuartion,
  displayDuration,
} from '@/common/tools/time_utils/time_utils';
import { Segment } from '@/proto/go.chromium.org/luci/analysis/proto/v1/test_variant_branches.pb';
import { Invocation } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/invocation.pb';
import {
  TestVariant,
  TestVariantStatus,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_variant.pb';
import {
  useInvocation,
  useProject,
  useTestVariant,
} from '@/test_investigation/context';
import { constructTestHistoryUrl } from '@/test_investigation/utils/test_info_utils';

import { useTestVariantBranch } from '../context/context';

// --- POD (Plain Old Data) Type Definitions ---
interface InternalFailureRateInfo {
  formattedRate: string;
  statusType: SemanticStatusType;
}

type PresubmitRunOutcome =
  | 'Passing'
  | 'Failing'
  | 'Flaky'
  | 'Unknown'
  | 'Skipped'
  | 'Error';

interface ActionDescriptor {
  text: string;
  href: string;
  openInNewTab?: boolean;
}

export interface AnalysisItemContent {
  key: string;
  status?: SemanticStatusType;
  text: string;
  actions?: ActionDescriptor[];
}

const NO_ANALYSIS_TEXT = 'No analysis available for test history.';
const MISSING_INVOCATION_SOURCES_TEXT_LOCAL =
  'Historical analysis is unavailable because the invocation is missing source code information (e.g., commit position).';
const NO_HISTORY_SEGMENTS_TEXT_LOCAL =
  'No historical segments found for this test variant.';

// --- AnalysisItem Subcomponent ---
interface AnalysisItemProps {
  item: AnalysisItemContent;
}

function AnalysisItem({ item }: AnalysisItemProps) {
  let iconElement: React.ReactElement | null = null;
  if (item.status) {
    const style = getStatusStyle(item.status);
    if (style.icon) {
      iconElement = createElement(style.icon, {
        sx: {
          fontSize: 18,
          color: style.iconColor || style.textColor,
        },
      });
    } else {
      iconElement = (
        <InfoOutlinedIcon
          sx={{ fontSize: 18, color: style.textColor || 'action' }}
        />
      );
    }
  } else {
    iconElement = <InfoOutlinedIcon sx={{ fontSize: 18 }} color="action" />;
  }

  return (
    <Box
      sx={{ display: 'flex', alignItems: 'flex-start', width: '100%', mb: 1 }}
    >
      {iconElement && <Box sx={{ mr: 1, mt: '3px' }}>{iconElement}</Box>}
      <Box sx={{ flexGrow: 1 }}>
        <Typography
          variant="body2"
          component="div"
          sx={{ '& > p': { margin: 0 }, whiteSpace: 'pre-line' }}
        >
          {item.text}
        </Typography>
        {item.actions && item.actions.length > 0 && (
          <Box sx={{ mt: 0.5 }}>
            {item.actions.map((action, index) => (
              <Link
                key={index}
                href={action.href}
                target={action.openInNewTab ? '_blank' : '_self'}
                rel={action.openInNewTab ? 'noopener noreferrer' : undefined}
                variant="caption"
                sx={{ mr: 1 }}
              >
                {action.text}
              </Link>
            ))}
          </Box>
        )}
      </Box>
    </Box>
  );
}
AnalysisItem.displayName = 'AnalysisItem';

// --- Local Helper Functions ---
function isoStringToLuxonDateTime(isoString?: string): DateTime | undefined {
  if (!isoString) return undefined;
  const dt = DateTime.fromISO(isoString, { zone: 'utc' });
  return dt.isValid ? dt : undefined;
}

function localFormatDurationSince(
  isoString?: string,
  nowDateTime: DateTime = DateTime.now(),
): string | undefined {
  if (!isoString) return undefined;
  const pastDateTime = isoStringToLuxonDateTime(isoString);
  if (!pastDateTime || !pastDateTime.isValid) return undefined;

  const duration = nowDateTime.diff(pastDateTime);
  const approxDurationText = displayApproxDuartion(duration);
  return approxDurationText && approxDurationText !== 'N/A'
    ? `${approxDurationText} ago`
    : undefined;
}

function localFormatTimeDifference(
  startDateIso?: string,
  endDateIso?: string,
): string | undefined {
  const startDt = isoStringToLuxonDateTime(startDateIso);
  const endDt = isoStringToLuxonDateTime(endDateIso);

  if (!startDt || !startDt.isValid || !endDt || !endDt.isValid)
    return undefined;

  let duration = endDt.diff(startDt);
  if (duration.toMillis() < 0) {
    duration = duration.negate();
  }
  return displayDuration(duration);
}

function localDetermineRateBoxStatusType(
  ratePercent: number,
): SemanticStatusType {
  if (ratePercent < 1) return 'success';
  if (ratePercent >= 1 && ratePercent < 5) return 'info';
  if (ratePercent >= 5 && ratePercent < 95) return 'warning';
  if (ratePercent >= 95) return 'error';
  return 'unknown';
}

function localCreateRateInfoFromSegment(
  segment: Segment,
): InternalFailureRateInfo {
  if (!segment.counts) {
    return { formattedRate: 'N/A', statusType: 'unknown' };
  }
  const { unexpectedResults = 0, totalResults = 0 } = segment.counts;
  const ratePercent =
    totalResults > 0 ? (unexpectedResults / totalResults) * 100 : 0;
  const statusType = localDetermineRateBoxStatusType(ratePercent);
  return {
    formattedRate: `${ratePercent.toFixed(0)}%`,
    statusType,
  };
}

function localGetSimpleStatusDescription(
  statusType: SemanticStatusType | undefined,
): string {
  if (!statusType) return 'UNKNOWN';
  switch (statusType) {
    case 'success':
      return 'PASSING';
    case 'error':
      return 'FAILING';
    case 'warning':
    case 'info':
      return 'FLAKY/UNSTABLE';
    default:
      return 'UNKNOWN';
  }
}

function localGetPresubmitRunOutcome(
  testVariant: TestVariant,
): PresubmitRunOutcome {
  switch (testVariant.status) {
    case TestVariantStatus.UNEXPECTED:
      return 'Failing';
    case TestVariantStatus.FLAKY:
      return 'Flaky';
    case TestVariantStatus.EXPECTED:
      return 'Passing';
    case TestVariantStatus.EXONERATED:
      return 'Failing';
    case TestVariantStatus.UNEXPECTEDLY_SKIPPED:
      return 'Skipped';
    default:
      return 'Unknown';
  }
}

interface AnalysisTextAndStatus {
  analysisText: string;
  itemStatus: SemanticStatusType | undefined;
}

function _getPresubmitBaseSegmentStatusText(clBaseSegment: Segment): {
  textPart: string;
  rateInfo: InternalFailureRateInfo;
} {
  const baseRateInfo = localCreateRateInfoFromSegment(clBaseSegment);
  const baseStatusDescription = localGetSimpleStatusDescription(
    baseRateInfo.statusType,
  );
  return {
    textPart: `where the test was ${baseStatusDescription} (~${baseRateInfo.formattedRate} failure rate)`,
    rateInfo: baseRateInfo,
  };
}

function _getPresubmitDurationBeforeText(
  clBaseSegment: Segment,
  clBaseSegmentIndex: number,
  timeOfThisExecutionDt: DateTime,
  invocationCommitPosition: number,
  allSegments: readonly Segment[],
): string {
  const clBaseSegmentStartTimeDt = isoStringToLuxonDateTime(
    clBaseSegment.startHour,
  );
  let beforeClause = '';

  if (clBaseSegmentStartTimeDt?.isValid) {
    const durationBeforeExecution = timeOfThisExecutionDt.diff(
      clBaseSegmentStartTimeDt,
    );
    if (durationBeforeExecution.as('days') > 2) {
      const durationText = localFormatTimeDifference(
        clBaseSegment.startHour,
        timeOfThisExecutionDt.toISO(),
      );
      if (durationText)
        beforeClause = ` for ${durationText} before this execution`;
    } else {
      const timeSinceSegmentStart = localFormatTimeDifference(
        clBaseSegment.startHour,
        timeOfThisExecutionDt.toISO(),
      );
      const commitPositionsSinceSegmentStart =
        invocationCommitPosition - Number(clBaseSegment.startPosition);
      beforeClause = ` which started ${timeSinceSegmentStart || 'just'}
      and ${commitPositionsSinceSegmentStart} commit(s) before this CL's base`;

      const segmentBeforeClBaseIndex = clBaseSegmentIndex + 1;
      if (segmentBeforeClBaseIndex < allSegments.length) {
        const segmentBeforeClBase = allSegments[segmentBeforeClBaseIndex];
        const rateBoxBeforeBase =
          localCreateRateInfoFromSegment(segmentBeforeClBase);
        beforeClause += `. Prior to that, it was ${localGetSimpleStatusDescription(rateBoxBeforeBase.statusType)}
        (~${rateBoxBeforeBase.formattedRate} failure rate)`;
      } else {
        const baseStatusDesc = localGetSimpleStatusDescription(
          localCreateRateInfoFromSegment(clBaseSegment).statusType,
        );
        beforeClause += `. This appears to be a newly ${baseStatusDesc === 'PASSING' ? 'stable' : 'regressed/introduced'}
        state for the test`;
      }
    }
  }
  return beforeClause;
}

function _getPresubmitDurationAfterText(
  clBaseSegment: Segment,
  clBaseSegmentIndex: number,
  timeOfThisExecutionDt: DateTime,
  currentTimeForAgoDt: DateTime,
  allSegments: readonly Segment[],
  latestPostsubmitSegment: Segment,
): { text: string; isBaseCurrentlyActiveOnMain: boolean } {
  const clBaseSegmentEndTimeDt = isoStringToLuxonDateTime(
    clBaseSegment.endHour,
  );
  let afterClause = '';
  const baseStatusDescription = localGetSimpleStatusDescription(
    localCreateRateInfoFromSegment(clBaseSegment).statusType,
  );
  let isBaseCurrentlyActiveOnMain = false;

  if (clBaseSegment === latestPostsubmitSegment) {
    // Check if the base segment is the current latest
    isBaseCurrentlyActiveOnMain = true;
    if (timeOfThisExecutionDt < currentTimeForAgoDt) {
      const durationSinceExecution = localFormatTimeDifference(
        timeOfThisExecutionDt.toISO(),
        currentTimeForAgoDt.toISO(),
      );
      if (
        durationSinceExecution &&
        durationSinceExecution !== 'a moment' &&
        !durationSinceExecution.startsWith('0 ms')
      ) {
        afterClause = ` and this state has continued on the main branch for ${durationSinceExecution} (until now)`;
      } else {
        afterClause = ` and this state (${baseStatusDescription}) is current on the main branch`;
      }
    } else {
      afterClause = ` and this state (${baseStatusDescription}) is current on the main branch`;
    }
  } else {
    const timeSinceExecution = currentTimeForAgoDt.diff(timeOfThisExecutionDt);
    if (timeSinceExecution.as('days') > 2) {
      if (
        clBaseSegmentEndTimeDt?.isValid &&
        clBaseSegmentEndTimeDt > timeOfThisExecutionDt
      ) {
        const durationSegmentContinued = localFormatTimeDifference(
          timeOfThisExecutionDt.toISO(),
          clBaseSegment.endHour,
        );
        if (
          durationSegmentContinued &&
          durationSegmentContinued !== 'a moment' &&
          !durationSegmentContinued.startsWith('0 ms')
        ) {
          afterClause = ` and this state continued for ${durationSegmentContinued} after the CL's base commit`;
        }
      }
    } else {
      const segmentAfterClBaseIndex = clBaseSegmentIndex - 1;
      if (segmentAfterClBaseIndex >= 0) {
        const segmentAfterClBase = allSegments[segmentAfterClBaseIndex];
        const rateBoxAfterBase =
          localCreateRateInfoFromSegment(segmentAfterClBase);
        afterClause = `. Following the CL's base commit, the test transitioned to
        ${localGetSimpleStatusDescription(rateBoxAfterBase.statusType)} (~${rateBoxAfterBase.formattedRate} failure rate)`;
      } else {
        afterClause = `. This state (${baseStatusDescription}) was the most recent behavior recorded after the CL's base commit`;
      }
    }
  }
  return { text: afterClause, isBaseCurrentlyActiveOnMain };
}

function _buildPresubmitAnalysis(
  segments: readonly Segment[],
  testVariant: TestVariant,
  clBaseSegment: Segment | undefined,
  clBaseSegmentIndex: number,
  latestPostsubmitSegment: Segment,
  latestPostsubmitRateInfo: InternalFailureRateInfo,
  invocationCommitPosition: number | undefined,
  timeOfThisExecutionDt: DateTime | undefined,
  currentTimeForAgoDt: DateTime,
): AnalysisTextAndStatus {
  const presubmitOutcome = localGetPresubmitRunOutcome(testVariant);
  let analysisText = '';
  let itemStatus: SemanticStatusType | undefined =
    latestPostsubmitRateInfo.statusType;
  let mainBranchInfoCoveredInAfterClause = false;

  if (
    clBaseSegment &&
    timeOfThisExecutionDt?.isValid &&
    invocationCommitPosition !== undefined
  ) {
    const { textPart: baseStatusTextPart, rateInfo: baseRateInfo } =
      _getPresubmitBaseSegmentStatusText(clBaseSegment);
    analysisText = `This CL was applied to a base commit ${baseStatusTextPart}`;

    analysisText += _getPresubmitDurationBeforeText(
      clBaseSegment,
      clBaseSegmentIndex,
      timeOfThisExecutionDt,
      invocationCommitPosition,
      segments,
    );

    const { text: afterText, isBaseCurrentlyActiveOnMain } =
      _getPresubmitDurationAfterText(
        clBaseSegment,
        clBaseSegmentIndex,
        timeOfThisExecutionDt,
        currentTimeForAgoDt,
        segments,
        latestPostsubmitSegment,
      );
    analysisText += afterText;
    analysisText += '.';
    itemStatus = baseRateInfo.statusType;
    mainBranchInfoCoveredInAfterClause = isBaseCurrentlyActiveOnMain;
  } else {
    analysisText = `This CL attempt is ${presubmitOutcome}. `;
    if (clBaseSegment && !timeOfThisExecutionDt?.isValid) {
      const baseCommitRateInfo = localCreateRateInfoFromSegment(clBaseSegment);
      analysisText += `The CL was applied to a base commit where the test was observed as
      ${localGetSimpleStatusDescription(baseCommitRateInfo.statusType)} (~${baseCommitRateInfo.formattedRate} failure rate).
      Execution time data is unavailable. `;
      itemStatus = baseCommitRateInfo.statusType;
    } else if (!clBaseSegment && invocationCommitPosition !== undefined) {
      analysisText += `The specific base commit for this CL (#${invocationCommitPosition})
      does not fall into a distinct historical segment. `;
    } else {
      analysisText += `The base commit for this CL could not be determined or matched to history. `;
    }
  }

  if (!mainBranchInfoCoveredInAfterClause) {
    const latestMainStatusDescription = localGetSimpleStatusDescription(
      latestPostsubmitRateInfo.statusType,
    );
    const latestMainAgeText = latestPostsubmitSegment.startHour
      ? ` (segment started ${localFormatDurationSince(latestPostsubmitSegment.startHour, currentTimeForAgoDt)})`
      : '';
    analysisText += ` For reference, the test is currently observed as ${latestMainStatusDescription}
    (~${latestPostsubmitRateInfo.formattedRate} failure rate) on the main branch${latestMainAgeText}.`;
    if (!clBaseSegment && itemStatus === latestPostsubmitRateInfo.statusType) {
      // No change to itemStatus
    } else if (!clBaseSegment) {
      itemStatus = latestPostsubmitRateInfo.statusType;
    }
  }
  return { analysisText: analysisText.trim(), itemStatus };
}

function _buildPostsubmitAnalysis(
  segments: readonly Segment[],
  contextualSegment: Segment | undefined,
  contextualSegmentIndex: number,
  latestPostsubmitRateInfo: InternalFailureRateInfo,
  invocation: Invocation,
  invocationCommitPosition: number | undefined,
  currentTimeForAgoDt: DateTime,
): AnalysisTextAndStatus {
  let analysisText = '';
  let itemStatus: SemanticStatusType | undefined =
    latestPostsubmitRateInfo.statusType;

  if (contextualSegment && contextualSegmentIndex !== -1) {
    const contextualRateInfo =
      localCreateRateInfoFromSegment(contextualSegment);
    itemStatus = contextualRateInfo.statusType;
    const contextualStatusDescription = localGetSimpleStatusDescription(
      contextualRateInfo.statusType,
    );
    const contextualStatusText = `At this commit position, the test was ${contextualStatusDescription}
    (~${contextualRateInfo.formattedRate} failure rate)`;
    const contextualAgeText = contextualSegment.startHour
      ? ` (segment started ${localFormatDurationSince(contextualSegment.startHour, currentTimeForAgoDt)})`
      : '';
    analysisText = `${contextualStatusText}${contextualAgeText}. `;

    const prevHistoricalSegment =
      contextualSegmentIndex < segments.length - 1
        ? segments[contextualSegmentIndex + 1]
        : undefined;
    const nextHistoricalSegment =
      contextualSegmentIndex > 0
        ? segments[contextualSegmentIndex - 1]
        : undefined;

    if (!prevHistoricalSegment) {
      analysisText += 'This is the oldest recorded history. ';
    } else {
      analysisText += `It transitioned from ~${localCreateRateInfoFromSegment(prevHistoricalSegment).formattedRate} failure rate. `;
    }
    if (!nextHistoricalSegment) {
      analysisText += 'This is the most recent behavior segment. ';
    } else {
      analysisText += `Subsequently, it transitioned to
      ~${localCreateRateInfoFromSegment(nextHistoricalSegment).formattedRate} failure rate. `;
    }
  } else {
    analysisText = `Could not determine specific history for this commit. Latest on main:
    ${localGetSimpleStatusDescription(latestPostsubmitRateInfo.statusType)} (~${latestPostsubmitRateInfo.formattedRate} rate).`;
    const invocationCommitStr =
      invocation.sourceSpec?.sources?.gitilesCommit?.position;
    if (invocationCommitPosition !== undefined)
      analysisText += `(Invocation commit: #${invocationCommitPosition}). `;
    else if (invocationCommitStr)
      analysisText += `(Invocation commit: "${invocationCommitStr}" - not parseable). `;
    else analysisText += `(Invocation commit position unavailable). `;
    itemStatus = latestPostsubmitRateInfo.statusType;
  }
  return { analysisText: analysisText.trim(), itemStatus };
}

function generateHistoryAnalysisItemContent(
  segments: readonly Segment[] | undefined,
  invocation: Invocation,
  testVariant: TestVariant,
  allTestHistoryLink?: string,
  currentTimeForAgoIso?: string,
): AnalysisItemContent | null {
  const currentTimeForAgoDt = currentTimeForAgoIso
    ? isoStringToLuxonDateTime(currentTimeForAgoIso)
    : DateTime.now();
  if (!currentTimeForAgoDt || !currentTimeForAgoDt.isValid) {
    return {
      key: 'history-analysis',
      text: 'Error processing current time.',
      status: 'error',
    };
  }

  const hasInvocationSourceSpec = !!(
    invocation.sourceSpec?.sources?.gitilesCommit &&
    (invocation.sourceSpec.sources.gitilesCommit.host ||
      invocation.sourceSpec.sources.gitilesCommit.project ||
      invocation.sourceSpec.sources.gitilesCommit.ref ||
      invocation.sourceSpec.sources.gitilesCommit.position)
  );
  let analysisResult: AnalysisTextAndStatus;

  if (!hasInvocationSourceSpec) {
    analysisResult = {
      analysisText: MISSING_INVOCATION_SOURCES_TEXT_LOCAL,
      itemStatus: 'warning',
    };
  } else {
    const isPresubmitResult =
      (invocation.sourceSpec?.sources?.changelists?.length || 0) > 0;
    const presubmitOutcome = isPresubmitResult
      ? localGetPresubmitRunOutcome(testVariant)
      : 'Unknown';

    if (!segments || segments.length === 0) {
      let text = NO_HISTORY_SEGMENTS_TEXT_LOCAL;
      if (isPresubmitResult) {
        text = `This CL attempt is ${presubmitOutcome}. No post-submit history segments are available for this test variant.`;
      }
      analysisResult = { analysisText: text, itemStatus: 'info' };
    } else {
      const invocationCommitStr =
        invocation.sourceSpec?.sources?.gitilesCommit?.position;
      let invocationCommitPosition: number | undefined;
      if (invocationCommitStr) {
        const parsedPosition = parseInt(invocationCommitStr, 10);
        if (!isNaN(parsedPosition)) invocationCommitPosition = parsedPosition;
      }

      let timeOfThisExecutionDt = isoStringToLuxonDateTime(
        invocation.finalizeTime,
      );
      if (!timeOfThisExecutionDt || !timeOfThisExecutionDt.isValid) {
        if (
          testVariant.results &&
          testVariant.results.length > 0 &&
          testVariant.results[0].result?.startTime
        ) {
          timeOfThisExecutionDt = isoStringToLuxonDateTime(
            testVariant.results[0].result.startTime,
          );
        }
      }

      let clBaseOrContextualSegment: Segment | undefined;
      let clBaseOrContextualSegmentIndex = -1;
      if (invocationCommitPosition !== undefined) {
        for (let i = 0; i < segments.length; i++) {
          const segment = segments[i];
          const startPos = Number(segment.startPosition);
          const endPos = Number(segment.endPosition);
          if (
            invocationCommitPosition >= startPos &&
            invocationCommitPosition <= endPos
          ) {
            clBaseOrContextualSegment = segment;
            clBaseOrContextualSegmentIndex = i;
            break;
          }
        }
      }
      const latestPostsubmitSegment = segments[0];
      const latestPostsubmitRateInfo = localCreateRateInfoFromSegment(
        latestPostsubmitSegment,
      );

      if (isPresubmitResult) {
        analysisResult = _buildPresubmitAnalysis(
          segments,
          testVariant,
          clBaseOrContextualSegment,
          clBaseOrContextualSegmentIndex,
          latestPostsubmitSegment,
          latestPostsubmitRateInfo,
          invocationCommitPosition,
          timeOfThisExecutionDt,
          currentTimeForAgoDt,
        );
      } else {
        analysisResult = _buildPostsubmitAnalysis(
          segments,
          clBaseOrContextualSegment,
          clBaseOrContextualSegmentIndex,
          latestPostsubmitRateInfo,
          invocation,
          invocationCommitPosition,
          currentTimeForAgoDt,
        );
      }
    }
  }

  const actions: ActionDescriptor[] = [];
  if (allTestHistoryLink) {
    actions.push({
      text: 'View all test history',
      href: allTestHistoryLink,
      openInNewTab: true,
    });
  }

  return {
    key: 'history-analysis',
    text: analysisResult.analysisText.trim() || NO_ANALYSIS_TEXT,
    status: analysisResult.itemStatus,
    actions: actions.length > 0 ? actions : undefined,
  };
}

// --- Main AnalysisSubsection Component ---
interface AnalysisSubsectionProps {
  currentTimeForAgoIso?: string;
}

export function AnalysisSubsection({
  currentTimeForAgoIso,
}: AnalysisSubsectionProps) {
  const project = useProject();
  const invocation = useInvocation();
  const testVariant = useTestVariant();
  const testVariantBranch = useTestVariantBranch();

  const allTestHistoryLink = useMemo(() => {
    if (!project || !testVariant?.testId) {
      // testVariant might be null initially
      return undefined; // Or a fallback like '#'
    }
    return constructTestHistoryUrl(
      project,
      testVariant.testId,
      testVariant.variant?.def,
    );
  }, [project, testVariant?.testId, testVariant?.variant]);

  const historyAnalysisItemContent = useMemo(() => {
    if (!invocation || !testVariant) return null;
    const rawSegments = testVariantBranch?.segments;

    return generateHistoryAnalysisItemContent(
      rawSegments,
      invocation,
      testVariant,
      allTestHistoryLink,
      currentTimeForAgoIso,
    );
  }, [
    invocation,
    testVariant,
    testVariantBranch,
    allTestHistoryLink,
    currentTimeForAgoIso,
  ]);

  return (
    <Box sx={{ flex: 1 }}>
      <Typography
        variant="subtitle1"
        component="div"
        gutterBottom
        sx={{ fontWeight: 'medium' }}
      >
        Analysis
      </Typography>

      {historyAnalysisItemContent ? (
        <AnalysisItem item={historyAnalysisItemContent} />
      ) : !invocation || !testVariant ? (
        <Typography variant="body2" color="text.disabled">
          Loading analysis data...
        </Typography>
      ) : (
        <Typography variant="body2" color="text.disabled">
          {NO_ANALYSIS_TEXT}
        </Typography>
      )}
    </Box>
  );
}
