// src/test_investigation/components/test_info/overview/overview_history_section.tsx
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

import ArrowBackIcon from '@mui/icons-material/ArrowBack';
import { Box, ButtonBase, Link, Typography, Tooltip } from '@mui/material';
import { DateTime } from 'luxon';
import React, { memo, useCallback, useState, useMemo } from 'react';

import {
  SemanticStatusType,
  getStatusStyle,
} from '@/common/styles/status_styles';
import { displayApproxDuartion } from '@/common/tools/time_utils/time_utils';
import { Segment } from '@/proto/go.chromium.org/luci/analysis/proto/v1/test_variant_branches.pb';
import {
  useInvocation,
  useProject,
  useTestVariant,
} from '@/test_investigation/context';
import { constructTestHistoryUrl } from '@/test_investigation/utils/test_info_utils';

import { CLsPopover } from '../cls_popver';
// Assuming these hooks are correctly set up by TestInfoProvider and other providers
import { useFormattedCLs } from '../context';
// RateBox is removed in favor of FailureRateView
// import { RateBox } from '../rate_box';
import { useTestVariantBranch } from '../context/context';
import { NO_HISTORY_DATA_TEXT, NO_CLS_TEXT } from '../types';

// Local Type Definitions
interface LocalFormattedCLInfo {
  // This should align with what useFormattedCLs provides
  display: string;
  url: string;
  key: string;
}

interface FailureRateInfo {
  formattedRate: string;
  statusType: SemanticStatusType;
}

interface LocalSegmentPoint {
  rateInfo: FailureRateInfo;
  isContextual: boolean;
  startPosition: number;
  endPosition: number;
  startHour?: string;
}

interface ProcessedHistoryDisplayData {
  displayedSegmentPoints: LocalSegmentPoint[];
  hasMoreNewer: boolean;
  hasMoreOlder: boolean;
}

// --- FailureRateView Component ---
interface FailureRateViewProps {
  info: FailureRateInfo;
}
const FailureRateView = memo(function FailureRateView({
  info,
}: FailureRateViewProps) {
  const style = getStatusStyle(info.statusType);
  return (
    <Typography
      component="span"
      variant="body2"
      sx={{
        color: style.textColor,
        fontWeight: 'medium',
        padding: '2px 4px',
        borderRadius: '4px',
        backgroundColor: style.backgroundColor
          ? style.backgroundColor
          : 'transparent',
      }}
    >
      {info.formattedRate}
    </Typography>
  );
});
FailureRateView.displayName = 'FailureRateView';

// --- Visual indicators for history boundaries (from previous step) ---
const VerticalBar = memo(function VerticalBar({
  tooltipTitle,
}: {
  tooltipTitle: string;
}) {
  return (
    <Tooltip title={tooltipTitle} arrow>
      <Box
        sx={{
          width: '3px',
          height: '20px',
          backgroundColor: 'text.disabled',
          alignSelf: 'center',
          borderRadius: '1px',
        }}
      />
    </Tooltip>
  );
});

const EllipsisIndicator = memo(function EllipsisIndicator({
  tooltipTitle,
}: {
  tooltipTitle: string;
}) {
  return (
    <Tooltip title={tooltipTitle} arrow>
      <Typography
        variant="h6"
        sx={{
          color: 'text.disabled',
          lineHeight: 'normal',
          px: 0.5,
          alignSelf: 'center',
        }}
      >
        ...
      </Typography>
    </Tooltip>
  );
});

// --- Local Helper Functions ---
function isoStringToLuxonDateTime(isoString?: string): DateTime | undefined {
  if (!isoString) return undefined;
  const dt = DateTime.fromISO(isoString, { zone: 'utc' });
  return dt.isValid ? dt : undefined;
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

function localCreateFailureRateInfoFromSegment(
  segment: Segment,
): FailureRateInfo {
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

// Constants from the new file version
const clHistoryLinkSuffix = '/+log';

export function OverviewHistorySection() {
  const allFormattedCLs = useFormattedCLs() as readonly LocalFormattedCLInfo[]; // Assuming useFormattedCLs returns this type
  const invocation = useInvocation();
  // const testVariant = useTestVariant(); // May not be needed here directly if commit pos from invocation
  const testVariantBranch = useTestVariantBranch(); // Assume this hook provides TestVariantBranch | null | undefined
  const testVariant = useTestVariant();
  const project = useProject();
  const rawSegments = testVariantBranch?.segments;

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

  // For "ago" calculations, using a stable "now" for the render pass.
  // Could be new Date() if precise "now" per render is fine, or passed from parent for testability.
  const currentTimeForAgo = useMemo(() => new Date(), []);

  const processedHistoryData = useMemo((): ProcessedHistoryDisplayData => {
    const defaultDisplay: ProcessedHistoryDisplayData = {
      displayedSegmentPoints: [],
      hasMoreNewer: false,
      hasMoreOlder: false,
    };

    if (!invocation || !rawSegments || rawSegments.length === 0) {
      return defaultDisplay;
    }

    const invocationCommitStr =
      invocation.sourceSpec?.sources?.gitilesCommit?.position;
    let invocationCommitPosition: number | undefined;
    if (invocationCommitStr) {
      const parsedPosition = parseInt(invocationCommitStr, 10);
      if (!isNaN(parsedPosition)) invocationCommitPosition = parsedPosition;
    }

    let contextualSegment: Segment | undefined;
    let contextualSegmentIndex = -1;

    if (invocationCommitPosition !== undefined) {
      for (let i = 0; i < rawSegments.length; i++) {
        const segment = rawSegments[i];
        const startPos = Number(segment.startPosition);
        const endPos = Number(segment.endPosition);
        if (
          invocationCommitPosition >= startPos &&
          invocationCommitPosition <= endPos
        ) {
          contextualSegment = segment;
          contextualSegmentIndex = i;
          break;
        }
      }
    }

    const displayedSegmentPoints: LocalSegmentPoint[] = [];
    let hasMoreNewer = false;
    let hasMoreOlder = false;
    let indexOfLeftmostDisplayed = -1;
    let indexOfRightmostDisplayed = -1;
    const nowDt = DateTime.fromJSDate(currentTimeForAgo);

    const createSegmentPoint = (
      segment: Segment,
      isCtx: boolean,
    ): LocalSegmentPoint => {
      let startHourDisplay: string | undefined;
      if (segment.startHour) {
        // segment.startHour is expected as ISO string
        const segmentStartTimeDt = isoStringToLuxonDateTime(segment.startHour);
        if (segmentStartTimeDt?.isValid && nowDt?.isValid) {
          const duration = nowDt.diff(segmentStartTimeDt);
          const approxDurationText = displayApproxDuartion(duration);
          if (approxDurationText && approxDurationText !== 'N/A') {
            startHourDisplay = `${approxDurationText} ago`;
          }
        }
      }
      return {
        rateInfo: localCreateFailureRateInfoFromSegment(segment),
        isContextual: isCtx,
        startPosition: Number(segment.startPosition),
        endPosition: Number(segment.endPosition),
        startHour: startHourDisplay,
      };
    };

    if (contextualSegment && contextualSegmentIndex !== -1) {
      let nextHistoricalSegment: Segment | undefined;
      let prevHistoricalSegment: Segment | undefined;
      indexOfLeftmostDisplayed = contextualSegmentIndex;
      indexOfRightmostDisplayed = contextualSegmentIndex;

      if (contextualSegmentIndex > 0) {
        nextHistoricalSegment = rawSegments[contextualSegmentIndex - 1];
        indexOfLeftmostDisplayed = contextualSegmentIndex - 1;
      }
      if (contextualSegmentIndex < rawSegments.length - 1) {
        prevHistoricalSegment = rawSegments[contextualSegmentIndex + 1];
        indexOfRightmostDisplayed = contextualSegmentIndex + 1;
      }

      if (nextHistoricalSegment) {
        displayedSegmentPoints.push(
          createSegmentPoint(nextHistoricalSegment, false),
        );
      }
      displayedSegmentPoints.push(createSegmentPoint(contextualSegment, true));
      if (prevHistoricalSegment) {
        displayedSegmentPoints.push(
          createSegmentPoint(prevHistoricalSegment, false),
        );
      }
      hasMoreNewer = indexOfLeftmostDisplayed > 0;
      hasMoreOlder = indexOfRightmostDisplayed < rawSegments.length - 1;
    } else {
      const latestSegment = rawSegments[0];
      displayedSegmentPoints.push(createSegmentPoint(latestSegment, true));
      indexOfLeftmostDisplayed = 0;

      if (rawSegments.length > 1) {
        const prevSegment = rawSegments[1];
        displayedSegmentPoints.push(createSegmentPoint(prevSegment, false));
        indexOfRightmostDisplayed = 1;
      } else {
        indexOfRightmostDisplayed = 0;
      }
      hasMoreNewer = false;
      hasMoreOlder = rawSegments.length > displayedSegmentPoints.length;
    }

    if (displayedSegmentPoints.length === 0 && rawSegments.length > 0) {
      displayedSegmentPoints.push(createSegmentPoint(rawSegments[0], true));
      hasMoreNewer = false;
      hasMoreOlder = rawSegments.length > 1;
    }

    return { displayedSegmentPoints, hasMoreNewer, hasMoreOlder };
  }, [rawSegments, invocation, currentTimeForAgo]);

  const { displayedSegmentPoints, hasMoreNewer, hasMoreOlder } =
    processedHistoryData;
  const visualItems: React.ReactNode[] = [];

  if (displayedSegmentPoints && displayedSegmentPoints.length > 0) {
    if (!hasMoreNewer) {
      visualItems.push(
        <VerticalBar
          key="start-bar"
          tooltipTitle="This is the newest recorded history"
        />,
      );
    } else {
      visualItems.push(
        <EllipsisIndicator
          key="start-ellipsis"
          tooltipTitle="More recent history available"
        />,
      );
    }

    displayedSegmentPoints.forEach((point) => {
      visualItems.push(
        <ArrowBackIcon
          key={`arrow-to-${point.startPosition}-${point.endPosition}`}
          sx={{ color: 'text.disabled', alignSelf: 'center' }}
        />,
      );
      visualItems.push(
        <Tooltip
          key={`segment-${point.startPosition}-${point.endPosition}`}
          title={
            `Segment: ${point.startPosition} - ${point.endPosition}` +
            (point.startHour ? ` (started ${point.startHour})` : '') +
            (point.isContextual ? ' (Contextual to Invocation Commit)' : '')
          }
          arrow
        >
          <Box
            sx={{
              border: point.isContextual
                ? '2px solid var(--gm3-color-primary)'
                : '1px solid transparent',
              padding: point.isContextual ? '2px' : '3px',
              borderRadius: '4px',
              backgroundColor: point.isContextual
                ? 'var(--gm3-color-primary-container-translucent)'
                : 'transparent',
              display: 'inline-block',
            }}
          >
            <FailureRateView info={point.rateInfo} />
          </Box>
        </Tooltip>,
      );
    });

    visualItems.push(
      <ArrowBackIcon
        key="arrow-after-last"
        sx={{ color: 'text.disabled', alignSelf: 'center' }}
      />,
    );

    if (!hasMoreOlder) {
      visualItems.push(
        <VerticalBar
          key="end-bar"
          tooltipTitle="This is the oldest recorded history"
        />,
      );
    } else {
      visualItems.push(
        <EllipsisIndicator
          key="end-ellipsis"
          tooltipTitle="More older history available"
        />,
      );
    }
  }

  const [clPopoverAnchorEl, setClPopoverAnchorEl] =
    useState<HTMLElement | null>(null);
  const handleCLPopoverOpen = useCallback(
    (event: React.MouseEvent<HTMLElement>) => {
      setClPopoverAnchorEl(event.currentTarget);
    },
    [],
  );
  const handleCLPopoverClose = useCallback(() => {
    setClPopoverAnchorEl(null);
  }, []);
  const clPopoverOpen = Boolean(clPopoverAnchorEl);

  // Fallback if invocation is not available for CLs, though it should be if history is shown
  const clsToDisplay = allFormattedCLs || [];

  return (
    <>
      <Typography variant="subtitle2" gutterBottom color="text.primary">
        History (failure rate):
      </Typography>
      {visualItems.length > 0 ? (
        <Box sx={{ mb: 1 }}>
          <Box
            sx={{
              display: 'flex',
              alignItems: 'center',
              gap: 0.5,
              mb: 0.5,
              flexWrap: 'wrap',
            }}
          >
            {visualItems.map((item, index) => (
              <React.Fragment key={`visual-item-${index}`}>
                {item}
              </React.Fragment>
            ))}
            <Link
              href={allTestHistoryLink} // Still uses the local const
              variant="caption"
              sx={{
                ml: 'auto',
                whiteSpace: 'nowrap',
                alignSelf: 'center',
                pl: 1,
              }}
            >
              View full history
            </Link>
          </Box>
        </Box>
      ) : (
        <Typography variant="body2" color="text.disabled" sx={{ mb: 1 }}>
          {NO_HISTORY_DATA_TEXT}{' '}
          {/* No complex analysisText here, just plain fallback */}
        </Typography>
      )}

      <Typography variant="body2" color="text.secondary" component="div">
        CL:{' '}
        {clsToDisplay.length === 0 && (
          <Typography component="span" color="text.disabled">
            {NO_CLS_TEXT}
          </Typography>
        )}
        {clsToDisplay.length === 1 && (
          <Link
            href={clsToDisplay[0].url}
            target="_blank"
            rel="noopener noreferrer"
            underline="hover"
          >
            {clsToDisplay[0].display}
          </Link>
        )}
        {clsToDisplay.length > 1 && (
          <>
            <Link
              href={clsToDisplay[0].url}
              target="_blank"
              rel="noopener noreferrer"
              underline="hover"
            >
              {clsToDisplay[0].display}
            </Link>
            <ButtonBase
              onClick={handleCLPopoverOpen}
              aria-describedby="cl-popover-overview"
              sx={{
                ml: 0.5,
                textDecoration: 'underline',
                color: 'primary.main',
                cursor: 'pointer',
                typography: 'body2',
              }}
            >
              + {clsToDisplay.length - 1} more
            </ButtonBase>
          </>
        )}
        {clsToDisplay.length > 0 && clsToDisplay[0].url && (
          <Link
            href={clsToDisplay[0].url + clHistoryLinkSuffix}
            target="_blank"
            rel="noopener noreferrer"
            underline="hover"
            sx={{ ml: 0.5 }}
          >
            (View history)
          </Link>
        )}
        <CLsPopover
          anchorEl={clPopoverAnchorEl}
          open={clPopoverOpen}
          onClose={handleCLPopoverClose}
          id="cl-popover-overview"
          // Assuming CLsPopover now gets its CL data from useFormattedCLs implicitly or via a prop
          // If it needs allFormattedCLs explicitly, it should be passed.
          // The new mainline file didn't show CLsPopover props.
        />
      </Typography>
    </>
  );
}
