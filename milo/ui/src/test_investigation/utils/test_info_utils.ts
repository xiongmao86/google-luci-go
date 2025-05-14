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

import { SemanticStatusType } from '@/common/styles/status_styles';
import { Segment } from '@/proto/go.chromium.org/luci/analysis/proto/v1/test_variant_branches.pb';
import {
  StringPair,
  GerritChange,
  Variant,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/common.pb';
import { Invocation } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/invocation.pb';
import { TestLocation } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_metadata.pb';
import { TestResult_Status } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_result.pb';
import {
  TestVariant,
  TestVariantStatus,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_variant.pb';
import { Timestamp } from '@/proto/google/protobuf/timestamp.pb';

// Core data shapes defined and exported by these utils
export interface FormattedCLInfo {
  display: string;
  url: string;
  key: string;
}

export interface RateBoxDisplayInfo {
  text: string;
  statusType: SemanticStatusType;
  ariaLabel: string;
}

export interface SegmentPoint {
  rateBox: RateBoxDisplayInfo;
  isContextual: boolean;
  startPosition: number;
  endPosition: number;
  startHour?: string;
}

export interface ProcessedTestHistory {
  displayedSegmentPoints: SegmentPoint[];
  analysisText: string;
  latestPostsubmitRateBox?: RateBoxDisplayInfo;
  hasMoreNewer?: boolean;
  hasMoreOlder?: boolean;
}

type PresubmitRunOutcome =
  | 'Passing'
  | 'Failing'
  | 'Flaky'
  | 'Unknown'
  | 'Skipped'
  | 'Error';

const NO_HISTORY_DATA_TEXT = 'No history data available for this test variant.';
const DAY_IN_MS = 24 * 60 * 60 * 1000;

export function getInvocationTag(
  tags: readonly StringPair[] | undefined,
  key: string,
): string | undefined {
  return tags?.find((tag) => tag.key === key)?.value;
}

export function getCommitInfoFromInvocation(
  invocation: Invocation | null,
): string | undefined {
  if (!invocation) return undefined;
  const gc = invocation.sourceSpec?.sources?.gitilesCommit;
  if (gc) {
    let str =
      gc.ref?.replace(/^refs\/heads\//, '').replace(/^refs\/tags\//, 'tag:') ||
      '';
    if (gc.commitHash) {
      str += `${str ? '@' : ''}${gc.commitHash.substring(0, 8)}`;
    }
    if (gc.position) {
      str += ` (#${gc.position})`;
    }
    return str || undefined;
  }
  const commitHashFromTag = getInvocationTag(
    invocation.tags,
    'git.commit.hash',
  );
  if (commitHashFromTag) {
    return `${commitHashFromTag.substring(0, 8)} (from tag)`;
  }
  return undefined;
}

export function getVariantValue(
  variantDef: Variant | undefined,
  key: string,
): string | undefined {
  return variantDef?.def?.[key];
}

export function formatAllCLs(
  gerritChanges: readonly GerritChange[] | undefined,
): FormattedCLInfo[] {
  if (!gerritChanges?.length) return [];
  return gerritChanges
    .map((cl, i) => {
      if (!cl.host || !cl.project || !cl.change) return null;
      const pPath = cl.project.startsWith('/') ? cl.project : `/${cl.project}`;
      let url = `https://${cl.host}/c${pPath}/+/${cl.change}`;
      let disp = `CL ${cl.change}`;
      if (cl.patchset && cl.patchset !== '0') {
        url += `/${cl.patchset}`;
        disp += `/${cl.patchset}`;
      }
      return {
        display: disp,
        url,
        key: `${cl.host}-${cl.project}-${cl.change}-${cl.patchset || i}`,
      };
    })
    .filter((clInfo): clInfo is FormattedCLInfo => clInfo !== null);
}

function timestampToDate(ts?: Timestamp | string | Date): Date | undefined {
  if (!ts) return undefined;
  if (ts instanceof Date) return ts;
  if (typeof ts === 'string') {
    const d = new Date(ts);
    return isNaN(d.getTime()) ? undefined : d;
  }
  // Check if ts is a valid Timestamp-like object (has seconds property)
  if (
    typeof ts === 'object' &&
    'seconds' in ts &&
    ts.seconds !== null &&
    ts.seconds !== undefined
  ) {
    const t = ts as Timestamp;
    const secs =
      typeof t.seconds === 'bigint' ? Number(t.seconds) : Number(t.seconds);
    const nanos = Number(t.nanos || 0);
    return new Date(secs * 1000 + nanos / 1000000);
  }
  return undefined;
}

export function formatDurationSince(
  ts?: Timestamp | string,
  now: Date = new Date(),
): string | undefined {
  const date = timestampToDate(ts);
  if (!date) return undefined;

  const diffMs = now.getTime() - date.getTime();

  if (diffMs < 0) return 'just now';

  const diffSeconds = Math.floor(diffMs / 1000);
  const diffMinutes = Math.floor(diffSeconds / 60);
  const diffHours = Math.floor(diffMinutes / 60);

  if (diffHours < 1) {
    if (diffMinutes < 1) return 'just now';
    return `${diffMinutes} minute${diffMinutes !== 1 ? 's' : ''} ago`;
  }
  if (diffHours < 24)
    return `${diffHours} hour${diffHours !== 1 ? 's' : ''} ago`;
  const diffDays = Math.floor(diffHours / 24);
  return `${diffDays} day${diffDays !== 1 ? 's' : ''} ago`;
}

function formatTimeDifference(
  startDateInput: Date | Timestamp | string | undefined,
  endDateInput: Date | Timestamp | string | undefined,
  reportInDaysIfPossible: boolean = false,
  absoluteValue: boolean = true,
): string | undefined {
  const startDate = timestampToDate(startDateInput);
  const endDate = timestampToDate(endDateInput);

  if (!startDate || !endDate) return undefined;

  let diffMs = endDate.getTime() - startDate.getTime();
  if (absoluteValue) diffMs = Math.abs(diffMs);

  const diffDays = Math.floor(diffMs / DAY_IN_MS);
  const diffHours = Math.floor((diffMs % DAY_IN_MS) / (60 * 60 * 1000));
  const diffMinutes = Math.floor((diffMs % (60 * 60 * 1000)) / (60 * 1000));

  if (reportInDaysIfPossible && diffDays > 0) {
    return `${diffDays} day${diffDays !== 1 ? 's' : ''}`;
  }

  if (diffDays > 0) {
    return `${diffDays} day${diffDays !== 1 ? 's' : ''}${diffHours > 0 ? ` and ${diffHours} hour${diffHours !== 1 ? 's' : ''}` : ''}`;
  }
  if (diffHours > 0) {
    return `${diffHours} hour${diffHours !== 1 ? 's' : ''}${
      diffMinutes > 0
        ? ` and ${diffMinutes} minute${diffMinutes !== 1 ? 's' : ''}`
        : ''
    }`;
  }
  if (diffMinutes > 0) {
    return `${diffMinutes} minute${diffMinutes !== 1 ? 's' : ''}`;
  }
  if (diffMs > 1000) {
    return 'less than a minute';
  }
  return 'a moment';
}

export function determineRateBoxStatusType(
  ratePercent: number,
): SemanticStatusType {
  if (ratePercent < 1) return 'success';
  if (ratePercent >= 1 && ratePercent < 5) return 'info';
  if (ratePercent >= 5 && ratePercent < 95) return 'warning';
  if (ratePercent >= 95) return 'error';
  return 'unknown';
}

function createRateBoxInfoFromSegment(segment: Segment): RateBoxDisplayInfo {
  if (!segment.counts) {
    return {
      text: 'N/A',
      statusType: 'unknown',
      ariaLabel: 'Data not available for this segment',
    };
  }
  const { unexpectedResults = 0, totalResults = 0 } = segment.counts;
  const ratePercent =
    totalResults > 0 ? (unexpectedResults / totalResults) * 100 : 0;
  const statusType = determineRateBoxStatusType(ratePercent);
  return {
    text: `${ratePercent.toFixed(0)}%`,
    statusType,
    ariaLabel: `Failure rate ${ratePercent.toFixed(0)}%`,
  };
}

function getSimpleStatusDescription(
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

function getPresubmitRunOutcome(testVariant: TestVariant): PresubmitRunOutcome {
  if (!testVariant.results || testVariant.results.length === 0) {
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
  let numFailed = 0;
  let numPassed = 0;
  let numExecutedAndRelevant = 0;
  let hasExecutionError = false;
  let hasPrecluded = false;
  let numSkipped = 0;
  let totalResults = 0;
  for (const tvResultLink of testVariant.results) {
    const result = tvResultLink.result;
    if (!result) continue;
    totalResults++;
    switch (result.statusV2) {
      case TestResult_Status.FAILED:
        numFailed++;
        numExecutedAndRelevant++;
        break;
      case TestResult_Status.PASSED:
        numPassed++;
        numExecutedAndRelevant++;
        break;
      case TestResult_Status.SKIPPED:
        numSkipped++;
        break;
      case TestResult_Status.EXECUTION_ERRORED:
        hasExecutionError = true;
        break;
      case TestResult_Status.PRECLUDED:
        hasPrecluded = true;
        break;
      default:
        break;
    }
  }
  if (numFailed > 0)
    return numPassed > 0 && numExecutedAndRelevant > 1 ? 'Flaky' : 'Failing';
  if (numPassed > 0 && numExecutedAndRelevant > 0) return 'Passing';
  if (testVariant.status === TestVariantStatus.FLAKY) return 'Flaky';
  if (hasExecutionError || hasPrecluded) return 'Error';
  if (numSkipped > 0 && numSkipped === totalResults) return 'Skipped';
  return 'Unknown';
}

export function processTestHistorySegments(
  segments: readonly Segment[] | undefined,
  invocation: Invocation | null,
  testVariant: TestVariant | null,
  currentTimeForAgo: Date = new Date(),
): ProcessedTestHistory {
  const defaultResult: ProcessedTestHistory = {
    displayedSegmentPoints: [],
    analysisText: NO_HISTORY_DATA_TEXT,
    hasMoreNewer: false,
    hasMoreOlder: false,
  };

  if (!invocation || !testVariant) return defaultResult;

  const isPresubmitResult =
    (invocation.sourceSpec?.sources?.changelists?.length || 0) > 0;
  const presubmitOutcome = isPresubmitResult
    ? getPresubmitRunOutcome(testVariant)
    : 'Unknown';

  if (!segments || segments.length === 0) {
    if (isPresubmitResult) {
      return {
        ...defaultResult,
        analysisText: `This CL attempt is ${presubmitOutcome}. No post-submit history is available for this test variant.`,
      };
    }
    return defaultResult;
  }

  const invocationCommitStr =
    invocation.sourceSpec?.sources?.gitilesCommit?.position;
  let invocationCommitPosition: number | undefined;
  if (invocationCommitStr) {
    const parsedPosition = parseInt(invocationCommitStr, 10);
    if (!isNaN(parsedPosition)) invocationCommitPosition = parsedPosition;
  }

  let timeOfThisExecution = timestampToDate(invocation.finalizeTime);
  if (!timeOfThisExecution) {
    if (
      testVariant.results &&
      testVariant.results.length > 0 &&
      testVariant.results[0].result?.startTime
    ) {
      timeOfThisExecution = timestampToDate(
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

  const displayedSegmentPoints: SegmentPoint[] = [];
  let analysisText = '';
  const latestPostsubmitSegment = segments[0];
  const latestPostsubmitRateBox = createRateBoxInfoFromSegment(
    latestPostsubmitSegment,
  );
  let hasMoreNewer = false;
  let hasMoreOlder = false;
  let indexOfLeftmostDisplayed = -1;
  let indexOfRightmostDisplayed = -1;

  if (isPresubmitResult) {
    const clBaseSegment = clBaseOrContextualSegment;
    const clOutcome = presubmitOutcome;

    if (
      clBaseSegment &&
      timeOfThisExecution &&
      invocationCommitPosition !== undefined
    ) {
      const baseRateBox = createRateBoxInfoFromSegment(clBaseSegment);
      const baseStatusDescription = getSimpleStatusDescription(
        baseRateBox.statusType,
      );
      analysisText = `This CL was applied to a base commit where the test was ${baseStatusDescription} (~${baseRateBox.text} failure rate)`;

      const clBaseSegmentStartTime = timestampToDate(clBaseSegment.startHour);
      const clBaseSegmentEndTime = timestampToDate(clBaseSegment.endHour);
      let beforeClause = '';
      let afterClause = '';

      if (clBaseSegmentStartTime) {
        const durationSegmentExistedBeforeExecutionMs =
          timeOfThisExecution.getTime() - clBaseSegmentStartTime.getTime();
        if (durationSegmentExistedBeforeExecutionMs > 2 * DAY_IN_MS) {
          beforeClause = ` for ${formatTimeDifference(clBaseSegmentStartTime, timeOfThisExecution, true)} before this execution`;
        } else {
          const timeSinceSegmentStartToExecution = formatTimeDifference(
            clBaseSegmentStartTime,
            timeOfThisExecution,
          );
          const commitPositionsSinceSegmentStart =
            invocationCommitPosition - Number(clBaseSegment.startPosition);
          beforeClause = ` which started ${
            timeSinceSegmentStartToExecution || 'just'
          } and ${commitPositionsSinceSegmentStart} commit(s) before this CL's base`;

          const segmentBeforeClBaseIndex = clBaseOrContextualSegmentIndex + 1;
          if (segmentBeforeClBaseIndex < segments.length) {
            const segmentBeforeClBase = segments[segmentBeforeClBaseIndex];
            const rateBoxBeforeBase =
              createRateBoxInfoFromSegment(segmentBeforeClBase);
            beforeClause += `. Prior to that, it was ${getSimpleStatusDescription(
              rateBoxBeforeBase.statusType,
            )} (~${rateBoxBeforeBase.text} failure rate)`;
          } else {
            beforeClause += `. This appears to be a newly ${
              baseStatusDescription === 'PASSING'
                ? 'stable'
                : 'regressed/introduced'
            } state for the test`;
          }
        }
      }
      analysisText += beforeClause;

      const timeSinceExecutionMs =
        currentTimeForAgo.getTime() - timeOfThisExecution.getTime();

      if (timeSinceExecutionMs > 2 * DAY_IN_MS) {
        if (
          clBaseSegmentEndTime &&
          clBaseSegmentEndTime > timeOfThisExecution
        ) {
          const durationSegmentContinuedAfterExecution = formatTimeDifference(
            timeOfThisExecution,
            clBaseSegmentEndTime,
            true,
          );
          if (
            durationSegmentContinuedAfterExecution &&
            durationSegmentContinuedAfterExecution !== 'a moment'
          ) {
            afterClause = ` and continued in this state for ${durationSegmentContinuedAfterExecution} after this execution`;
          }
        }
      } else {
        const segmentAfterClBaseIndex = clBaseOrContextualSegmentIndex - 1;
        if (segmentAfterClBaseIndex >= 0) {
          const segmentAfterClBase = segments[segmentAfterClBaseIndex];
          const rateBoxAfterBase =
            createRateBoxInfoFromSegment(segmentAfterClBase);
          afterClause = `. Following this, the test transitioned to ${getSimpleStatusDescription(
            rateBoxAfterBase.statusType,
          )} (~${rateBoxAfterBase.text} failure rate)`;
        } else {
          afterClause = `. This state (${baseStatusDescription}) has remained the most recent observed on the main branch`;
        }
      }
      analysisText += afterClause;
      analysisText += '.';
    } else {
      analysisText = `This CL attempt is ${clOutcome}. `;
      if (clBaseSegment && !timeOfThisExecution) {
        const baseCommitRateBox = createRateBoxInfoFromSegment(clBaseSegment);
        analysisText += `The CL was applied to a base commit where the test was observed as ${getSimpleStatusDescription(
          baseCommitRateBox.statusType,
        )} (~${
          baseCommitRateBox.text
        } failure rate). Execution time data is unavailable for further temporal analysis of this base segment relative to the CL. `;
      } else if (!clBaseSegment && invocationCommitPosition !== undefined) {
        analysisText += `The specific base commit for this CL (#${
          invocationCommitPosition
        }) does not fall into a distinct historical segment. `;
      } else {
        analysisText += `The base commit for this CL could not be determined or matched to history. `;
      }
      const latestMainStatusDescription = getSimpleStatusDescription(
        latestPostsubmitRateBox.statusType,
      );
      const latestMainAgeText = latestPostsubmitSegment.startHour
        ? ` (segment started ${formatDurationSince(latestPostsubmitSegment.startHour, currentTimeForAgo)})`
        : '';
      analysisText += `For reference, the test is currently observed as ${
        latestMainStatusDescription
      } (~${latestPostsubmitRateBox.text} failure rate) on the main branch${latestMainAgeText}.`;
    }

    displayedSegmentPoints.push({
      rateBox: latestPostsubmitRateBox,
      isContextual: false,
      startPosition: Number(latestPostsubmitSegment.startPosition),
      endPosition: Number(latestPostsubmitSegment.endPosition),
      startHour: formatDurationSince(
        latestPostsubmitSegment.startHour,
        currentTimeForAgo,
      ),
    });
    indexOfLeftmostDisplayed = 0;
    if (segments.length > 1) {
      const prevPostsubmitSegment = segments[1];
      displayedSegmentPoints.push({
        rateBox: createRateBoxInfoFromSegment(prevPostsubmitSegment),
        isContextual: false,
        startPosition: Number(prevPostsubmitSegment.startPosition),
        endPosition: Number(prevPostsubmitSegment.endPosition),
        startHour: formatDurationSince(
          prevPostsubmitSegment.startHour,
          currentTimeForAgo,
        ),
      });
      indexOfRightmostDisplayed = 1;
    } else {
      indexOfRightmostDisplayed = 0;
    }
    hasMoreNewer = false;
    hasMoreOlder = segments.length > displayedSegmentPoints.length;
  } else {
    // Postsubmit Scenario
    const contextualSegment = clBaseOrContextualSegment;
    const contextualSegmentIndex = clBaseOrContextualSegmentIndex;

    if (contextualSegment && contextualSegmentIndex !== -1) {
      let nextHistoricalSegment: Segment | undefined;
      let prevHistoricalSegment: Segment | undefined;
      indexOfLeftmostDisplayed = contextualSegmentIndex;
      indexOfRightmostDisplayed = contextualSegmentIndex;

      if (contextualSegmentIndex > 0) {
        nextHistoricalSegment = segments[contextualSegmentIndex - 1];
        indexOfLeftmostDisplayed = contextualSegmentIndex - 1;
      }
      if (contextualSegmentIndex < segments.length - 1) {
        prevHistoricalSegment = segments[contextualSegmentIndex + 1];
        indexOfRightmostDisplayed = contextualSegmentIndex + 1;
      }

      if (nextHistoricalSegment) {
        displayedSegmentPoints.push({
          rateBox: createRateBoxInfoFromSegment(nextHistoricalSegment),
          isContextual: false,
          startPosition: Number(nextHistoricalSegment.startPosition),
          endPosition: Number(nextHistoricalSegment.endPosition),
          startHour: formatDurationSince(
            nextHistoricalSegment.startHour,
            currentTimeForAgo,
          ),
        });
      }
      const contextualRateBoxInfo =
        createRateBoxInfoFromSegment(contextualSegment);
      displayedSegmentPoints.push({
        rateBox: contextualRateBoxInfo,
        isContextual: true,
        startPosition: Number(contextualSegment.startPosition),
        endPosition: Number(contextualSegment.endPosition),
        startHour: formatDurationSince(
          contextualSegment.startHour,
          currentTimeForAgo,
        ),
      });
      if (prevHistoricalSegment) {
        displayedSegmentPoints.push({
          rateBox: createRateBoxInfoFromSegment(prevHistoricalSegment),
          isContextual: false,
          startPosition: Number(prevHistoricalSegment.startPosition),
          endPosition: Number(prevHistoricalSegment.endPosition),
          startHour: formatDurationSince(
            prevHistoricalSegment.startHour,
            currentTimeForAgo,
          ),
        });
      }

      hasMoreNewer = indexOfLeftmostDisplayed > 0;
      hasMoreOlder = indexOfRightmostDisplayed < segments.length - 1;

      const contextualStatusDescription = getSimpleStatusDescription(
        contextualRateBoxInfo.statusType,
      );
      const contextualStatusText = `At this commit position, the test was ${
        contextualStatusDescription
      } (~${contextualRateBoxInfo.text} failure rate)`;
      const contextualAgeText = contextualSegment.startHour
        ? ` (segment started ${formatDurationSince(contextualSegment.startHour, currentTimeForAgo)})`
        : '';
      analysisText = `${contextualStatusText}${contextualAgeText}. `;

      if (
        !prevHistoricalSegment &&
        contextualSegmentIndex === segments.length - 1
      ) {
        analysisText +=
          'This is the oldest recorded history for the test variant. ';
        if (contextualRateBoxInfo.statusType !== 'success')
          analysisText +=
            'It might have been added in this state or regressed before this recorded period. ';
      } else if (prevHistoricalSegment) {
        const prevRateBox = createRateBoxInfoFromSegment(prevHistoricalSegment);
        analysisText += `It transitioned from a prior state of ~${prevRateBox.text} failure rate. `;
      }
      if (!nextHistoricalSegment && contextualSegmentIndex === 0) {
        analysisText +=
          'This is the most recent behavior segment for the test. ';
      } else if (nextHistoricalSegment) {
        const nextRateBox = createRateBoxInfoFromSegment(nextHistoricalSegment);
        analysisText += `Subsequently, it transitioned to a state of ~${nextRateBox.text} failure rate. `;
        if (
          contextualRateBoxInfo.statusType !== 'success' &&
          nextRateBox.statusType === 'success'
        )
          analysisText +=
            'The test appears to have been fixed in a later segment. ';
      }
    } else {
      displayedSegmentPoints.push({
        rateBox: latestPostsubmitRateBox,
        isContextual: true,
        startPosition: Number(latestPostsubmitSegment.startPosition),
        endPosition: Number(latestPostsubmitSegment.endPosition),
        startHour: formatDurationSince(
          latestPostsubmitSegment.startHour,
          currentTimeForAgo,
        ),
      });
      indexOfLeftmostDisplayed = 0;
      indexOfRightmostDisplayed = 0;
      analysisText = `The test's current failure rate on main branch is ~${latestPostsubmitRateBox.text}`;
      const latestAgeText = latestPostsubmitSegment.startHour
        ? ` (segment started ${formatDurationSince(latestPostsubmitSegment.startHour, currentTimeForAgo)})`
        : '';
      analysisText += `${latestAgeText}. `;

      if (segments.length > 1) {
        const prevPostsubmitSegment = segments[1];
        displayedSegmentPoints.push({
          rateBox: createRateBoxInfoFromSegment(prevPostsubmitSegment),
          isContextual: false,
          startPosition: Number(prevPostsubmitSegment.startPosition),
          endPosition: Number(prevPostsubmitSegment.endPosition),
          startHour: formatDurationSince(
            prevPostsubmitSegment.startHour,
            currentTimeForAgo,
          ),
        });
        indexOfRightmostDisplayed = 1;
        analysisText += `It transitioned from a prior state of ~${createRateBoxInfoFromSegment(prevPostsubmitSegment).text} failure rate. `;
      } else {
        analysisText += 'This is the only recorded history segment. ';
      }
      hasMoreNewer = false;
      hasMoreOlder = indexOfRightmostDisplayed < segments.length - 1;

      if (invocationCommitPosition !== undefined)
        analysisText += `(The specific commit position ${
          invocationCommitPosition
        } of this invocation did not directly match a known history segment). `;
      else if (invocationCommitStr)
        analysisText += `(Invocation commit position "${invocationCommitStr}" was not a parseable number). `;
      else analysisText += `(Invocation commit position was not available). `;
    }
  }

  if (displayedSegmentPoints.length === 0 && segments.length > 0) {
    displayedSegmentPoints.push({
      rateBox: latestPostsubmitRateBox,
      isContextual: true,
      startPosition: Number(latestPostsubmitSegment.startPosition),
      endPosition: Number(latestPostsubmitSegment.endPosition),
      startHour: formatDurationSince(
        latestPostsubmitSegment.startHour,
        currentTimeForAgo,
      ),
    });
    hasMoreNewer = false;
    hasMoreOlder = segments.length > 1;
    if (analysisText === NO_HISTORY_DATA_TEXT || analysisText.trim() === '') {
      analysisText = `Current failure rate is ~${latestPostsubmitRateBox.text}${
        latestPostsubmitSegment.startHour
          ? ` (since ${formatDurationSince(latestPostsubmitSegment.startHour, currentTimeForAgo)})`
          : ''
      }.`;
    }
  }

  return {
    displayedSegmentPoints,
    analysisText: analysisText.trim(),
    latestPostsubmitRateBox,
    hasMoreNewer,
    hasMoreOlder,
  };
}

export function constructFileBugUrl(
  invocation: Invocation | null,
  testVariant: TestVariant | null,
  builderName?: string,
  hotlistId?: string,
): string {
  if (!invocation || !testVariant)
    return 'about:blank#error-missing-invocation-or-testvariant';
  const testDisplayName = testVariant.testMetadata?.name || testVariant.testId;
  let primaryFailureReason = 'N/A';
  if (testVariant.results) {
    for (const tvResultLink of testVariant.results) {
      if (tvResultLink.result?.statusV2 === TestResult_Status.FAILED) {
        primaryFailureReason =
          tvResultLink.result.failureReason?.primaryErrorMessage ||
          'Unknown failure reason';
        break;
      }
    }
    if (
      primaryFailureReason === 'N/A' &&
      testVariant.status === TestVariantStatus.UNEXPECTED &&
      testVariant.results[0]?.result?.failureReason
    ) {
      primaryFailureReason =
        testVariant.results[0].result.failureReason.primaryErrorMessage ||
        'Unknown failure reason';
    }
  }
  const title = `Failure in ${testDisplayName} on ${builderName || 'unknown builder'}`;
  let buildUiLink = `[Build resource: ${invocation.producerResource || 'N/A'}]`;
  if (
    invocation.producerResource &&
    invocation.producerResource.includes('cr-buildbucket')
  ) {
    const bbBuildId = invocation.producerResource.split('/').pop();
    buildUiLink = bbBuildId
      ? `https://ci.chromium.org/b/${bbBuildId}`
      : buildUiLink;
  }
  const currentUrl =
    typeof window !== 'undefined' && window.location.href !== 'about:blank'
      ? window.location.href
      : '[Current Page URL]';
  const description = `Test: ${testDisplayName}\nVariant: ${JSON.stringify(
    testVariant.variant?.def || {},
  )}\nFailure Reason: ${primaryFailureReason}\n\nInvocation: ${
    invocation.name
  }\nBuild Link: ${buildUiLink}\nRealm: ${
    invocation.realm || 'N/A'
  }\n\nTest Investigation Page: ${
    currentUrl
  }\n\n(Auto-generated bug from Test Investigation Page)\n`;
  const params = new URLSearchParams();
  params.append('title', title);
  params.append('description', description);
  const componentId =
    testVariant.testMetadata?.bugComponent?.issueTracker?.componentId;
  if (componentId) params.append('component', componentId.toString());
  if (hotlistId && hotlistId !== '[HOTLIST_ID_PLACEHOLDER]')
    params.append('hotlistIds', hotlistId);
  return `https://b.corp.google.com/issues/new?${params.toString()}`;
}

export function constructCodesearchUrl(
  location?: TestLocation,
): string | undefined {
  if (!location?.fileName) return undefined;
  const filePath = location.fileName.startsWith('//')
    ? location.fileName.substring(2)
    : location.fileName;
  const params = new URLSearchParams();
  let query = `file:${filePath}`;
  if (location.repo) {
    try {
      if (location.repo.includes('://')) {
        const repoUrl = new URL(location.repo);
        const repoPath = repoUrl.pathname
          .replace(/^\/\+\//, '')
          .replace(/^\//, '');
        if (repoPath) query += ` repo:${repoPath}`;
      } else if (location.repo.trim() !== '') {
        query += ` repo:${location.repo.trim()}`;
      }
    } catch (e) {
      if (location.repo.trim() !== '') query += ` repo:${location.repo.trim()}`;
    }
  }
  if (location.line && location.line > 0) query += ` line:${location.line}`;
  params.append('q', query);
  return `https://source.corp.google.com/search?${params.toString()}`;
}
