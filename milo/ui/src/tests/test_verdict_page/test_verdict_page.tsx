// Copyright 2023 The LUCI Authors.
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

import Divider from '@mui/material/Divider';
import Grid from '@mui/material/Grid';
import LinearProgress from '@mui/material/LinearProgress';
import { useParams } from 'react-router-dom';

import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { PageMeta } from '@/common/components/page_meta';
import { UiPage } from '@/common/constants';
import { usePrpcQuery } from '@/common/hooks/prpc_query';
import { ResultDb } from '@/common/services/resultdb';

import { TestVariantContextProvider } from './context';
import { TestIdentifier } from './test_identifier';
import { VerdictDetails } from './verdict_details';
import { VerdictHeader } from './verdict_header';
import { VerdictInfo } from './verdict_info';
import { VerdictLogs } from './verdict_logs';

export function TestVerdictPage() {
  const { project, invID, testID, vHash } = useParams();

  if (!project || !invID || !testID || !vHash) {
    throw new Error(
      'Invalid URL parameters, please check the URL and try again.',
    );
  }

  const {
    data: results,
    error,
    isError,
    isLoading,
  } = usePrpcQuery({
    Service: ResultDb,
    host: SETTINGS.resultdb.host,
    method: 'batchGetTestVariants',
    request: {
      invocation: `invocations/${invID!}`,
      testVariants: [
        {
          testId: testID!,
          variantHash: vHash!,
        },
      ],
    },
  });

  if (isError) {
    throw error;
  }

  if (isLoading) {
    return <LinearProgress />;
  }

  if (!results || !results.testVariants || results.testVariants.length == 0) {
    throw new Error('No test verdict found matching the provided details.');
  }
  const variant = results.testVariants[0];
  const sources = variant.sourcesId
    ? results.sources[results.testVariants[0].sourcesId]
    : {};

  return (
    <Grid
      container
      sx={{
        px: 3,
      }}
      rowGap={1}
      flexDirection="column"
    >
      <PageMeta title="" selectedPage={UiPage.TestVerdict} project={project} />
      <TestVariantContextProvider
        invocationID={invID}
        variant={results.testVariants[0]}
        project={project}
        sources={sources}
      >
        <TestIdentifier
          status={results.testVariants![0].status}
          name={results.testVariants[0].testId}
        />
        <VerdictInfo />
        <VerdictHeader />
        <VerdictDetails />
        <Divider orientation="horizontal" flexItem />
        <VerdictLogs />
      </TestVariantContextProvider>
    </Grid>
  );
}

export const element = (
  // See the documentation for `<LoginPage />` for why we handle error this way.
  <RecoverableErrorBoundary key="test_verdict">
    <TestVerdictPage />
  </RecoverableErrorBoundary>
);
