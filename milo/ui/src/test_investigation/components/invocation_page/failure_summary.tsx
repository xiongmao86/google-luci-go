import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import {
  Accordion,
  AccordionDetails,
  AccordionSummary,
  Box,
  Link,
  Typography,
} from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import createDomPurify from 'dompurify';
import { useCallback, useMemo } from 'react';
import { Helmet } from 'react-helmet';
import { useParams } from 'react-router';

import { useResultDbClient } from '@/common/hooks/prpc_clients';
import {
  getStatusStyle,
  semanticStatusForTestVariant,
} from '@/common/styles/status_styles';
import { CopyToClipboard } from '@/generic_libs/components/copy_to_clipboard';
import { GetArtifactRequest } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/resultdb.pb';
import {
  TestResult,
  TestResult_Status,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_result.pb';
import { TestVariant } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_variant.pb';
import { TestResultBundle } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_variant.pb';
import { useFetchArtifactContentQuery } from '@/test_investigation/hooks/queries';

import { TextDiffArtifactView } from '../artifacts/artifact_content/text_diff_artifact_view';

export interface FailureSummaryProps {
  testVariant: TestVariant;
  testTextToCopy: string;
  rowLabel: string;
}
/*
async function fetchArtifactContent(artifact, isSummary) {
  if (!artifact || !artifact.fetchUrl || isSummary) {
    return {
      data: null,
      isText: false,
      contentType: null,
      error: new Error('Query ran when it should have been disabled'),
      sizeBytes: 0,
    };
  }

  const contentType = artifact.contentType || 'application/octet-stream';
  const isText = contentType.toLowerCase().startsWith('text/');

  try {
    const response = await fetch(artifact.fetchUrl);
    if (!response.ok) {
      throw new Error(
        `Failed to fetch artifact content: ${response.status} ${response.statusText}`,
      );
    }

    let data = null;
    if (isText) {
      data = await response.text();
    }

    return {
      data: data,
      isText,
      contentType,
      error: null,
      sizeBytes: artifact.sizeBytes,
    };
  } catch (e) {
    return {
      data: null,
      isText,
      contentType,
      error: e,
      sizeBytes: artifact.sizeBytes,
    };
  }
}*/

export function FailureSummary({
  testVariant,
  testTextToCopy,
  rowLabel,
}: FailureSummaryProps) {
  const client = useResultDbClient();
  const { invocationId } = useParams<{ invocationId: string }>();
  const domPurify = useMemo(() => {
    return createDomPurify(window);
  }, []);

  const getTestVariantURL = useCallback(
    (testId: string, variantHash: string) => {
      if (invocationId && testId && variantHash) {
        return `/ui/test-investigate/invocations/${invocationId}/tests/${encodeURIComponent(
          testId,
        )}/variants/${variantHash}`;
      }
      return '#';
    },
    [invocationId],
  );

  let failureSummaryText = '';
  const resultsBundle = testVariant.results as TestResultBundle[];
  const results: TestResult[] = resultsBundle
    .filter((resultsBundle) => resultsBundle.result !== undefined)
    .map((resultsBundle) => resultsBundle.result!);

  if (!results || results.length === 0) {
    failureSummaryText = '';
  }

  // Prioritise displaying failed -> skipped -> execution errored test results.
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
  let artifactName = '';
  if (resultToDisplay.summaryHtml) {
    const sanitizedHtml = domPurify.sanitize(resultToDisplay.summaryHtml, {
      ADD_TAGS: ['text-artifact'],
      ADD_ATTR: ['artifact-id'],
    });
    const tempDiv = document.createElement('div');
    tempDiv.innerHTML = sanitizedHtml;

    const textArtifactElement = tempDiv.querySelector('text-artifact');
    if (textArtifactElement) {
      const artifactID = textArtifactElement.getAttribute('artifact-id') || '';
      if (resultToDisplay.name && artifactID) {
        artifactName = `${resultToDisplay.name}/artifacts/${artifactID}`;
      }
    }
  }
  const { data: artifact } = useQuery({
    ...client.GetArtifact.query(
      GetArtifactRequest.fromPartial({ name: artifactName }),
    ),
  });

  const { data: artifactContentData } = useFetchArtifactContentQuery({
    artifactContentQueryEnabled: true,
    isSummary: false,
    artifact: artifact,
  });

  // Show in priority of failure or skipped reason -> stack trace -> summary_html.
  const summary =
    resultToDisplay.failureReason?.primaryErrorMessage ||
    resultToDisplay.failureReason?.errors?.[0]?.message ||
    resultToDisplay?.skippedReason?.reasonMessage;

  if (summary) {
    failureSummaryText = summary;
  }
  // If none of the above, display summary_html.
  if (resultToDisplay.summaryHtml) {
    const innerText = domPurify.sanitize(resultToDisplay.summaryHtml, {
      ALLOWED_TAGS: ['#text'],
    });
    failureSummaryText = innerText;
  }

  const semanticStatus = semanticStatusForTestVariant(testVariant);
  const styles = getStatusStyle(semanticStatus);
  const IconComponent = styles.icon;

  return (
    <>
      {failureSummaryText ? (
        <Accordion
          sx={{
            p: 0,
            border: 'none',
            backgroundColor: 'rgba(0, 0, 255, 0)',
          }}
        >
          <AccordionSummary
            expandIcon={<ExpandMoreIcon />}
            sx={{
              p: 0,
              flexDirection: 'row-reverse',
            }}
          >
            <Box
              sx={{
                display: 'flex',
                alignItems: 'center',
                gap: 0.5,
                p: 0,
              }}
            >
              {IconComponent && (
                <IconComponent
                  sx={{
                    fontSize: '18px',
                    color: styles.iconColor,
                  }}
                />
              )}
              <Box
                sx={{
                  display: 'flex',
                  alignItems: 'center',
                  maxWidth: '82vw',
                }}
              >
                <Link
                  href={getTestVariantURL(
                    testVariant.testId,
                    testVariant.variantHash,
                  )}
                  variant="body2"
                  sx={{
                    textAlign: 'left',
                    textTransform: 'none',
                    textDecoration: 'none',
                    color: styles.textColor,
                  }}
                  onClick={(e) => {
                    {
                      e.stopPropagation();
                    }
                  }}
                >
                  {rowLabel}
                </Link>
                <CopyToClipboard
                  textToCopy={testTextToCopy}
                  aria-label="Copy text."
                  sx={{ ml: 0.5, minWidth: '18px' }}
                />
                <Typography
                  variant="caption"
                  sx={{
                    p: 1,
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                    display: '-webkit-box',
                    WebkitLineClamp: '1',
                    whiteSpace: 'nowrap',
                    WebkitBoxOrient: 'vertical',
                    color: 'text.secondary',
                  }}
                >
                  {failureSummaryText}
                </Typography>
              </Box>
            </Box>
          </AccordionSummary>
          <AccordionDetails sx={{ p: 0 }}>
            {artifactContentData?.isText &&
            artifactContentData.data !== null &&
            artifactContentData.data !== '' ? (
              <Box
                component="pre"
                sx={{
                  whiteSpace: 'pre-wrap',
                  wordBreak: 'break-all',
                  maxHeight: '55vh',
                  overflowY: 'auto',
                  bgcolor: 'grey.100',
                  p: 1,
                  borderRadius: 1,
                  mt: 1,
                  fontSize: '0.8rem',
                }}
              >
                {artifactContentData.data}{' '}
              </Box>
            ) : (
              <Box sx={{ maxWidth: '90vw' }}>
                <Typography
                  sx={{
                    p: 1,
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                    display: '-webkit-box',
                    WebkitLineClamp: '6',
                    WebkitBoxOrient: 'vertical',
                  }}
                  variant="caption"
                >
                  {failureSummaryText}
                </Typography>
              </Box>
            )}
          </AccordionDetails>
        </Accordion>
      ) : (
        <>
          <Link
            href={getTestVariantURL(
              testVariant.testId,
              testVariant.variantHash,
            )}
            variant="body2"
            sx={{
              textAlign: 'left',
              textTransform: 'none',
              textDecoration: 'none',
              color: styles.textColor,
            }}
            onClick={(e) => {
              {
                e.stopPropagation();
              }
            }}
          >
            {rowLabel}
          </Link>
          <CopyToClipboard
            textToCopy={testTextToCopy}
            aria-label="Copy text."
            sx={{ ml: 0.5 }}
          />
        </>
      )}
    </>
  );
}
