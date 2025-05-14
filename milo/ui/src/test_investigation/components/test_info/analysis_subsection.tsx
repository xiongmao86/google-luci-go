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

import { Box, Link, Typography } from '@mui/material';

import { ProcessedTestHistory } from '../../utils/test_info_utils';

const NO_ANALYSIS_TEXT = 'No analysis available for test history.';

interface AnalysisSubsectionProps {
  processedHistory: ProcessedTestHistory;
  allTestHistoryLink?: string;
}

export function AnalysisSubsection({
  processedHistory,
  allTestHistoryLink,
}: AnalysisSubsectionProps): JSX.Element {
  const { analysisText } = processedHistory;
  // TODO: reintroduce analysis status icon.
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

      {analysisText && analysisText.trim() !== '' ? (
        <Typography
          variant="body2"
          component="div"
          sx={{
            display: 'flex',
            alignItems: 'flex-start',
            mb: 1,
            flexWrap: 'wrap',
          }}
        >
          <Box component="span" sx={{ mr: 0.5 }}>
            {analysisText}
          </Box>
          {allTestHistoryLink && (
            <Link
              href={allTestHistoryLink}
              sx={{
                whiteSpace: 'nowrap',
                alignSelf: 'center',
                display: 'inline-block',
              }}
              target="_blank"
              rel="noopener noreferrer"
              variant="body2"
            >
              View all test history
            </Link>
          )}
        </Typography>
      ) : (
        <Typography variant="body2" color="text.disabled">
          {NO_ANALYSIS_TEXT}
        </Typography>
      )}
    </Box>
  );
}
