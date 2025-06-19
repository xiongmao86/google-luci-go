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

import {
  Box,
  Chip,
  FormControl,
  MenuItem,
  Select,
  Typography,
  SelectChangeEvent,
} from '@mui/material';

import {
  getStatusStyle,
  SemanticStatusType,
} from '@/common/styles/status_styles';
import {
  FailureReason_Kind,
  failureReason_KindToJSON,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/failure_reason.pb';
import {
  SkippedReason_Kind,
  TestResult_Status,
  testResult_StatusToJSON,
  skippedReason_KindToJSON,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_result.pb';
import { TestResultBundle } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_variant.pb';

import { ClusteredResult } from './types';

interface ClusteringControlsProps {
  clusteredFailures: readonly ClusteredResult[];
  selectedClusterIndex: number;
  onClusterChange: (event: SelectChangeEvent<number>) => void;
  currentAttempts: readonly TestResultBundle[];
  selectedAttemptIndex: number;
  onAttemptChange: (event: SelectChangeEvent<number>) => void;
  currentCluster?: ClusteredResult;
}

function getResultStatusV2DisplayText(statusV2?: TestResult_Status): string {
  if (statusV2 === undefined) return 'N/A';
  switch (statusV2) {
    case TestResult_Status.PASSED:
      return 'Passed';
    case TestResult_Status.FAILED:
      return 'Failed';
    case TestResult_Status.SKIPPED:
      return 'Skipped';
    case TestResult_Status.EXECUTION_ERRORED:
      return 'Execution Error';
    case TestResult_Status.PRECLUDED:
      return 'Precluded';
    case TestResult_Status.STATUS_UNSPECIFIED:
      return 'Unspecified';
    default:
      return testResult_StatusToJSON(statusV2) || 'Unknown';
  }
}

function getSemanticStatus(statusV2?: TestResult_Status): SemanticStatusType {
  if (
    statusV2 === undefined ||
    statusV2 === TestResult_Status.STATUS_UNSPECIFIED
  ) {
    return 'unknown';
  }
  return testResult_StatusToJSON(statusV2).toLowerCase() as SemanticStatusType;
}

function getFailureReasonKindDisplayText(
  kind?: FailureReason_Kind,
): string | undefined {
  if (
    kind === undefined ||
    kind === FailureReason_Kind.KIND_UNSPECIFIED ||
    kind === FailureReason_Kind.ORDINARY
  ) {
    return undefined;
  }
  return failureReason_KindToJSON(kind)
    .split('_')
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1).toLowerCase())
    .join(' ');
}

function getSkippedReasonKindDisplayText(
  kind?: SkippedReason_Kind,
): string | undefined {
  if (kind === undefined || kind === SkippedReason_Kind.KIND_UNSPECIFIED) {
    return undefined;
  }
  return skippedReason_KindToJSON(kind)
    .split('_')
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1).toLowerCase())
    .join(' ');
}

export function ClusteringControls({
  clusteredFailures,
  selectedClusterIndex,
  onClusterChange,
  currentAttempts,
  selectedAttemptIndex,
  onAttemptChange,
  currentCluster,
}: ClusteringControlsProps) {
  if (!currentCluster) {
    // No cluster means no controls to show
    return null;
  }

  const clusterStatusSemantic = getSemanticStatus(
    currentAttempts[0]?.result?.statusV2,
  );
  const clusterStatusStyle = getStatusStyle(clusterStatusSemantic);

  return (
    <Box
      sx={{
        display: 'flex',
        alignItems: 'center',
        gap: 2,
        mb: 2,
        flexWrap: 'wrap',
      }}
    >
      <FormControl variant="standard" size="small" sx={{ minWidth: 180 }}>
        <Select
          value={selectedClusterIndex}
          onChange={onClusterChange}
          aria-label="Select Failure Cluster"
          variant="outlined"
          renderValue={(value) => {
            const statusDisplay = getResultStatusV2DisplayText(
              currentAttempts[0]?.result?.statusV2,
            );
            const failureKindDisplay = getFailureReasonKindDisplayText(
              currentCluster.failureKindKeyPart,
            );
            const skippedKindDisplay = getSkippedReasonKindDisplayText(
              currentCluster.skippedKindKeyPart,
            );
            let combinedLabel = statusDisplay;
            if (failureKindDisplay) {
              combinedLabel = `${statusDisplay} - ${failureKindDisplay}`;
            } else if (skippedKindDisplay) {
              combinedLabel = `${statusDisplay} - ${skippedKindDisplay}`;
            }
            return (
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                <Chip
                  size="small"
                  label={combinedLabel}
                  sx={{
                    backgroundColor: clusterStatusStyle.backgroundColor,
                    color: clusterStatusStyle.textColor,
                  }}
                />
                {` Cluster ${value + 1} of ${clusteredFailures.length}`}
              </Box>
            );
          }}
          sx={{
            fontSize: '0.875rem',
            '.MuiSelect-icon': { fontSize: '1.2rem' },
          }}
        >
          {clusteredFailures.map((cluster, index) => (
            <MenuItem
              key={cluster.clusterKey + index}
              value={index}
              sx={{ display: 'block' }}
            >
              <Box
                sx={{
                  display: 'flex',
                  flexDirection: 'column',
                  alignItems: 'flex-start',
                }}
              >
                <Box
                  sx={{
                    display: 'flex',
                    alignItems: 'center',
                    gap: 1,
                    mb: 0.5,
                  }}
                >
                  <Typography variant="body2" sx={{ fontWeight: 'medium' }}>
                    Cluster {index + 1}
                  </Typography>
                  {(() => {
                    const statusV2Display = getResultStatusV2DisplayText(
                      cluster.results[0]?.result?.statusV2,
                    );
                    const failureKindDisplay = getFailureReasonKindDisplayText(
                      cluster.failureKindKeyPart,
                    );
                    const skippedKindDisplay = getSkippedReasonKindDisplayText(
                      cluster.skippedKindKeyPart,
                    );
                    let combinedLabel = statusV2Display;
                    if (failureKindDisplay) {
                      combinedLabel = `${statusV2Display} - ${failureKindDisplay}`;
                    } else if (skippedKindDisplay) {
                      combinedLabel = `${statusV2Display} - ${skippedKindDisplay}`;
                    }
                    const semanticStatus = getSemanticStatus(
                      cluster.results[0]?.result?.statusV2,
                    );
                    const style = getStatusStyle(semanticStatus);

                    return (
                      <Chip
                        size="small"
                        label={combinedLabel}
                        sx={{
                          backgroundColor: style.backgroundColor,
                          color: style.textColor,
                        }}
                      />
                    );
                  })()}
                </Box>
                <Typography
                  variant="caption"
                  sx={{ color: 'text.secondary', textAlign: 'left' }}
                >
                  {cluster.originalFailureReason && (
                    <>
                      Reason: {cluster.originalFailureReason.substring(0, 140)}
                    </>
                  )}
                  {cluster.originalFailureReason.length > 140 ? '...' : ''}
                </Typography>
                <Typography
                  variant="caption"
                  sx={{ color: 'text.secondary', textAlign: 'left' }}
                >
                  ({cluster.results.length} attempt
                  {cluster.results.length > 1 ? 's' : ''})
                </Typography>
              </Box>
            </MenuItem>
          ))}
        </Select>
      </FormControl>
      <FormControl variant="standard" size="small" sx={{ minWidth: 180 }}>
        <Select
          value={selectedAttemptIndex}
          onChange={onAttemptChange}
          aria-label="Select Attempt"
          variant="outlined"
          renderValue={(value) =>
            `Attempt ${value + 1} of ${currentAttempts.length}`
          }
          sx={{
            fontSize: '0.875rem',
            '.MuiSelect-icon': { fontSize: '1.2rem' },
          }}
          disabled={currentAttempts.length <= 1}
        >
          {currentAttempts.map((_attemptBundle, index) => (
            <MenuItem key={index} value={index}>
              Attempt {index + 1}
            </MenuItem>
          ))}
        </Select>
      </FormControl>
    </Box>
  );
}
