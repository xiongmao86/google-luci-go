// Copyright 2024 The LUCI Authors.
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

import { LinearProgress } from '@mui/material';
import Link from '@mui/material/Link';
import { useQuery } from '@tanstack/react-query';
import { DateTime } from 'luxon';
import { Fragment } from 'react';

import { HtmlTooltip } from '@/common/components/html_tooltip';
import { RelativeTimestamp } from '@/common/components/relative_timestamp';
import { usePrpcServiceClient } from '@/common/hooks/prpc_query';
import {
  QueryTestHistoryRequest,
  TestHistoryClientImpl,
} from '@/proto/go.chromium.org/luci/analysis/proto/v1/test_history.pb';
import {
  TestVerdict,
  TestVerdictStatus,
  testVerdictStatusToJSON,
} from '@/proto/go.chromium.org/luci/analysis/proto/v1/test_verdict.pb';
import { BatchGetTestVariantsRequest } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/resultdb.pb';
import { useResultDbClient } from '@/test_verdict/hooks/prpc_clients';

const VERDICT_STATUS_CLASS_MAP: { [status: string]: string } = {
  [TestVerdictStatus.UNEXPECTED]: 'failure',
  [TestVerdictStatus.UNEXPECTEDLY_SKIPPED]: 'failure',
  [TestVerdictStatus.FLAKY]: 'started',
  [TestVerdictStatus.EXONERATED]: 'canceled',
  [TestVerdictStatus.EXPECTED]: 'success',
};

export interface TestHistorySparklineProps {
  project: string;
  subRealm: string;
  testId: string;
  variantHash: string;
}

export const TestHistorySparkline = ({
  project,
  subRealm,
  testId,
  variantHash,
}: TestHistorySparklineProps) => {
  const client = usePrpcServiceClient({
    host: SETTINGS.luciAnalysis.host,
    ClientImpl: TestHistoryClientImpl,
  });
  const req = QueryTestHistoryRequest.fromPartial({
    predicate: {
      subRealm,
      variantPredicate: {
        hashEquals: variantHash,
      },
    },
    project,
    pageSize: 10,
    testId,
  });
  const { data, isError } = useQuery({
    ...client.Query.query(req),
    keepPreviousData: true,
  });
  if (isError) {
    return <div>Error</div>;
  }

  return (
    <div style={{ display: 'flex' }}>
      {data?.verdicts.map((verdict) => (
        <HtmlTooltip
          key={verdict.invocationId}
          title={
            <Fragment>
              <div>
                <strong
                  className={VERDICT_STATUS_CLASS_MAP[verdict.status] || ''}
                >
                  {testVerdictStatusToJSON(verdict.status)}
                </strong>{' '}
                {verdict.partitionTime ? (
                  <RelativeTimestamp
                    timestamp={DateTime.fromISO(verdict.partitionTime)}
                  />
                ) : null}
              </div>
              <div>
                {verdict.status !== TestVerdictStatus.EXPECTED ? (
                  <FailureReasonDisplay
                    invocationId={verdict.invocationId}
                    testId={verdict.testId}
                    variantHash={verdict.variantHash}
                  />
                ) : null}
              </div>
            </Fragment>
          }
        >
          <Link
            href={testVerdictLink(verdict)}
            target="_blank"
            rel="noreferrer"
            onClick={(e) => e.stopPropagation()}
          >
            <div
              className={`${VERDICT_STATUS_CLASS_MAP[verdict.status] || 'scheduled'}-bg`}
              style={{ width: '11px', height: '18px' }}
            ></div>
          </Link>
        </HtmlTooltip>
      ))}
      <Link
        href={`https://ci.chromium.org/ui/test/${project}/${encodeURIComponent(testId)}?q=VHash:${variantHash}`}
        target="_blank"
        rel="noreferrer"
        onClick={(e) => e.stopPropagation()}
        style={{ textDecoration: 'none', color: '#000' }}
      >
        <div
          className={`scheduled-bg`}
          style={{
            width: '27px',
            height: '18px',
            fontSize: '24px',
            lineHeight: '12px',
            textAlign: 'center',
          }}
        >
          ...
        </div>
      </Link>
    </div>
  );
};

const testVerdictLink = (verdict: TestVerdict): string => {
  if (verdict.invocationId.startsWith('build-')) {
    return `https://ci.chromium.org/ui/b/${verdict.invocationId.substring(6)}/test-results?q=ID:${verdict.testId}`;
  }
  return `https://ci.chromium.org/ui/inv/${verdict.invocationId}/test-results?q=ID:${verdict.testId}`;
};

interface FailureReasonDisplayProps {
  invocationId: string;
  testId: string;
  variantHash: string;
}
const FailureReasonDisplay = ({
  invocationId,
  testId,
  variantHash,
}: FailureReasonDisplayProps) => {
  const client = useResultDbClient();
  const { data, error, isError, isLoading } = useQuery(
    client.BatchGetTestVariants.query(
      BatchGetTestVariantsRequest.fromPartial({
        invocation: `invocations/${invocationId}`,
        testVariants: [
          {
            testId,
            variantHash,
          },
        ],
      }),
    ),
  );
  if (isLoading) {
    return <LinearProgress />;
  }
  if (isError) {
    return (
      <div style={{ color: 'var(--failure-color)' }}>
        {(error as Error).message}
      </div>
    );
  }
  const failureReason = data?.testVariants[0].results.find(
    (r) => !r.result?.expected && r.result?.failureReason?.primaryErrorMessage,
  )?.result?.failureReason?.primaryErrorMessage;

  if (failureReason) {
    return <pre style={{ whiteSpace: 'pre-wrap' }}>{failureReason}</pre>;
  }
  return null;
};
