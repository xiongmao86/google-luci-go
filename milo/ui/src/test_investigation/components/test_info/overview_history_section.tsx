// src/test_investigation/components/test_info/overview_history_section.tsx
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
import React, { memo } from 'react';

import {
  FormattedCLInfo,
  ProcessedTestHistory,
} from '@/test_investigation/utils/test_info_utils';

import { RateBox } from './rate_box';

const NO_HISTORY_DATA_TEXT = 'No history data available for this test variant.';
const NO_CLS_TEXT = 'No CLs associated.';

// Visual indicators for history boundaries
const VerticalBar = memo(function VerticalBarComponent({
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

const EllipsisIndicator = memo(function EllipsisIndicatorComponent({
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

interface OverviewHistorySectionProps {
  processedHistory: ProcessedTestHistory;
  allTestHistoryLink: string;
  allFormattedCLs: readonly FormattedCLInfo[];
  onCLPopoverOpen: (event: React.MouseEvent<HTMLElement>) => void;
  clHistoryLinkSuffix: string;
}

export function OverviewHistorySection({
  processedHistory,
  allTestHistoryLink,
  allFormattedCLs,
  onCLPopoverOpen,
  clHistoryLinkSuffix,
}: OverviewHistorySectionProps): JSX.Element {
  const { displayedSegmentPoints, analysisText, hasMoreNewer, hasMoreOlder } =
    processedHistory;

  const visualItems: React.ReactNode[] = [];

  if (displayedSegmentPoints && displayedSegmentPoints.length > 0) {
    // 1. Add Left Cap (Bar or Ellipsis)
    if (!hasMoreNewer) {
      visualItems.push(
        <VerticalBar
          key="start-bar"
          tooltipTitle="This is the most recent recorded history"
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

    // 2. Add Segments and Arrows
    displayedSegmentPoints.forEach((point, index) => {
      // Add arrow connecting the previous item (cap or segment) to this segment
      visualItems.push(
        <ArrowBackIcon
          key={`arrow-before-${index}`}
          sx={{ color: 'text.disabled', alignSelf: 'center' }}
        />,
      );

      visualItems.push(
        <Tooltip
          key={`${point.startPosition}-${point.endPosition}-${index}`}
          title={
            `Segment: ${point.startPosition} - ${point.endPosition}` +
            (point.startHour ? ` (started ${point.startHour})` : '') +
            (point.isContextual ? ' (Current Invocation Context)' : '')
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
            }}
          >
            <RateBox info={point.rateBox} />
          </Box>
        </Tooltip>,
      );
    });

    // 3. Add Arrow after last segment connecting to Right Cap
    visualItems.push(
      <ArrowBackIcon
        key="arrow-after-last"
        sx={{ color: 'text.disabled', alignSelf: 'center' }}
      />,
    );

    // 4. Add Right Cap (Bar or Ellipsis)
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
              // Each item in visualItems is already a ReactNode with a key
              <React.Fragment key={index}>{item}</React.Fragment>
            ))}

            <Link
              href={allTestHistoryLink}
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
          {analysisText && analysisText !== NO_HISTORY_DATA_TEXT
            ? analysisText
            : NO_HISTORY_DATA_TEXT}
        </Typography>
      )}

      <Typography variant="body2" color="text.secondary" component="div">
        CL:{' '}
        {allFormattedCLs.length === 0 && (
          <Typography component="span" color="text.disabled">
            {NO_CLS_TEXT}
          </Typography>
        )}
        {allFormattedCLs.length === 1 && (
          <Link
            href={allFormattedCLs[0].url}
            target="_blank"
            rel="noopener noreferrer"
            underline="hover"
          >
            {allFormattedCLs[0].display}
          </Link>
        )}
        {allFormattedCLs.length > 1 && (
          <>
            <Link
              href={allFormattedCLs[0].url}
              target="_blank"
              rel="noopener noreferrer"
              underline="hover"
            >
              {allFormattedCLs[0].display}
            </Link>
            <ButtonBase
              onClick={onCLPopoverOpen}
              aria-describedby="cl-popover-overview"
              sx={{
                ml: 0.5,
                textDecoration: 'underline',
                color: 'primary.main',
                cursor: 'pointer',
                typography: 'body2',
              }}
            >
              + {allFormattedCLs.length - 1} more
            </ButtonBase>
          </>
        )}
        {allFormattedCLs.length > 0 && allFormattedCLs[0].url && (
          <Link
            href={allFormattedCLs[0].url + clHistoryLinkSuffix}
            target="_blank"
            rel="noopener noreferrer"
            underline="hover"
            sx={{ ml: 0.5 }}
          >
            (View history)
          </Link>
        )}
      </Typography>
    </>
  );
}
