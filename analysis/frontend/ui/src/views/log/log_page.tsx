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

import { useParams } from 'react-router-dom';

import Container from '@mui/material/Container';

import ErrorAlert from '@/components/error_alert/error_alert';
import { useQuery } from 'react-query';
import { GetArtifactRequest, getResultDBService, GetTestResultRequest, ListArtifactsRequest, QueryTestResultsRequest } from '@/services/resultdb';
import { prpcRetrier } from '@/services/shared_models';
import { Accordion, AccordionDetails, AccordionSummary, Chip, FormControlLabel, LinearProgress, Switch, Typography } from '@mui/material';
import LoadErrorAlert from '@/components/load_error_alert/load_error_alert';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import { getTestHistoryService, QueryTestHistoryRequest } from '@/services/test_history';
import { useState } from 'react';
import HelpTooltip from '@/components/help_tooltip/help_tooltip';


const LogPage = () => {
  const { project, invocationId, testId, resultId } = useParams();
  console.log('log page');
  const [artifact, setArtifact] = useState('');
  if (!project || !invocationId || !testId || !resultId) {
    return (
      <ErrorAlert
        errorTitle="Project, Invocation ID, Test ID or Result ID is not specified"
        errorText="Project, Invocation ID, Test ID or Result ID not specified in the URL, please make sure you have the correct URL and try again."
        showError />
    );
  }


  const resultName = `invocations/${encodeURIComponent(invocationId)}/tests/${encodeURIComponent(testId)}/results/${encodeURIComponent(resultId)}`;
  const artifactName = `${resultName}/artifacts/${encodeURIComponent(artifact)}`;

  const listArtifactsQuery = useQuery(['listArtifacts', resultName], async () => {
    const service = getResultDBService();
    const request: ListArtifactsRequest = {
      parent: resultName,
    };
    return await service.listArtifacts(request);
  }, {
    enabled: !!(invocationId && testId && resultId),
    retry: prpcRetrier,
  });
  const testQuery = useQuery(['test', resultName], async () => {
    const service = getResultDBService();
    const request: GetTestResultRequest = {
      name: resultName,
    };
    return await service.getTestResult(request);
  }, {
    enabled: !!(invocationId && testId && resultId),
    retry: prpcRetrier,
  });
  const historyQuery = useQuery(['testHistory', project, testId, testQuery.data?.variantHash], async () => {
    const service = getTestHistoryService();
    const request: QueryTestHistoryRequest = {
      project,
      testId,
      predicate: {
        variantPredicate: {
          hashEquals: testQuery.data?.variantHash || '',
        },
      },
    };
    return await service.query(request);
  }, {
    enabled: !!(project && testId && testQuery.data?.variantHash),
    retry: prpcRetrier,
  });

  const variant = testQuery.data?.variant.def;
  const testStatus = testQuery.data?.status || 'Loading...';
  const statusColor = testStatus == 'Loading...' ? 'default' : (testStatus == 'PASS' ? 'success' : 'error');

  const invocationsWithPasses = historyQuery.isSuccess && historyQuery.data ? (
    historyQuery.data.verdicts.filter(v => v.status == 'EXPECTED' || v.status == 'FLAKY').map(v => v.invocationId).slice(0, 5)
  ) : null;

  const passingInvocationId = invocationsWithPasses?.[0]
  const invQuery = useQuery(['queryTestResults', passingInvocationId, testId, JSON.stringify(variant)], async () => {
    const service = getResultDBService();
    const request: QueryTestResultsRequest = {
      invocations: [`invocations/${passingInvocationId}`],
      predicate: {
        testIdRegexp: `${testId}`,
        variant: {
          equals: {
            def: variant!,  // will not be undefined due to 'enabled' setting below.
          }
        }
      }
    };
    return await service.queryTestResults(request);
  }, {
    enabled: !!(passingInvocationId && testId && variant),
    retry: prpcRetrier,
  });

  const passTestResult = invQuery.data?.testResults.filter(tr => tr.status == 'PASS')?.[0] || null;
  const passingArtifactName = `${passTestResult?.name || ''}/artifacts/${encodeURIComponent(artifact)}`;

  return (
    <Container className='mt-1' maxWidth={false}>
      {testQuery.isLoading && (
        <LinearProgress />
      )}
      {
        testQuery.error && (
          <LoadErrorAlert
            entityName="test result"
            error={testQuery.error}
          />
        )
      }

      {
        historyQuery.error && (
          <LoadErrorAlert
            entityName="test history"
            error={historyQuery.error}
          />
        )
      }
      {testQuery.isSuccess && testQuery.data && <>
        <Accordion>
          <AccordionSummary expandIcon={<ExpandMoreIcon />}><Typography>{testQuery.data?.testMetadata?.name || testId} <Chip color={statusColor} label={testStatus}></Chip></Typography></AccordionSummary>
          <AccordionDetails>
            <table>
              <tbody>
                {Object.entries(testQuery.data.variant.def).map(([k, v]) => {
                  return <tr key={`variant:${k}`}>
                    <td><strong>{k}</strong></td>
                    <td><strong>{v}</strong></td>
                  </tr>
                })}
                {testQuery.data.tags.map(({ key, value }) => {
                  return <tr key={`tag:${key}`}>
                    <td>{key}</td>
                    <td>{value}</td>
                  </tr>
                })}
              </tbody>
            </table>
            <Typography color="grey.500">{invocationId} / {resultId}</Typography>
          </AccordionDetails>
        </Accordion>
        <div style={{ display: 'flex' }}>
          <div>
            <ul>
              {listArtifactsQuery.data?.artifacts.map(a => <li>
                <a href="#" onClick={e => {
                  e.preventDefault();
                  setArtifact(a.artifactId);
                }}>{a.artifactId}</a>
              </li>)}
            </ul>
          </div>
          {artifact && (<div><h1>{artifact}</h1>
            <Log artifactName={artifactName} passingArtifactName={passingArtifactName}></Log></div>)}
        </div>
      </>}
    </Container>
  );
};

interface LogProps {
  artifactName: string;
  passingArtifactName: string;
}

const useLogTextQuery = (artifactName: string) => {
  const artifactQuery = useQuery(['artifact', artifactName], async () => {
    const service = getResultDBService();
    const request: GetArtifactRequest = {
      name: artifactName,
    };
    return await service.getArtifact(request);
  }, {
    enabled: !!(artifactName),
    retry: prpcRetrier,
  });

  const logQuery = useQuery(['log', artifactQuery.data?.fetchUrl], async () => {
    const response = await fetch(artifactQuery.data?.fetchUrl || 'artifact not yet loaded');
    if (!response.ok) {
      throw new Error('Network response was not ok')
    }
    return response.text()
  }, {
    enabled: !!(artifactQuery.data?.fetchUrl),
  });
  return {
    ...logQuery,
    isSuccess: artifactQuery.isSuccess && logQuery.isSuccess,
    isLoading: artifactQuery.isLoading || logQuery.isLoading,
    error: artifactQuery.error || logQuery.error,
  }
}

const cleanRegex = /[\/+0-9a-zA-Z]{10,}=+|[\-0-9a-fA-F \t]{16,}|[0-9a-fA-Fx]{8,}|[0-9]+/g;

const Log = ({ artifactName, passingArtifactName }: LogProps) => {
  const {
    isLoading,
    isSuccess,
    error,
    data,
  } = useLogTextQuery(artifactName);
  const passQuery = useLogTextQuery(passingArtifactName);

  const [showAll, setShowAll] = useState(false);

  const clean = (line: string): string => {
    return line.replaceAll(cleanRegex, '0');
  }
  const passHashes: Set<string> = new Set();
  if (passQuery.data) {
    for (const line of passQuery.data.split('\n')) {
      passHashes.add(clean(line));
    }
  }

  interface Chunk {
    lines: string[];
    alsoInPasses: boolean;
  }
  const chunks: Chunk[] = [];
  if (data) {
    let currentChunk: Chunk | null = null;
    for (const line of data?.split('\n')) {
      if (passHashes.has(clean(line))) {
        if (!currentChunk?.alsoInPasses) {
          currentChunk = { lines: [], alsoInPasses: true };
          chunks.push(currentChunk);
        }
        currentChunk.lines.push(line);
      } else {
        if (!currentChunk || currentChunk.alsoInPasses) {
          currentChunk = { lines: [], alsoInPasses: false };
          chunks.push(currentChunk);
        }
        currentChunk.lines.push(line);
      }
    }
  }

  return (
    <>
      {(isLoading || passQuery.isLoading) && (
        <LinearProgress />
      )}
      {
        error && (
          <ErrorAlert
            errorTitle='Failed to load log'
            errorText={`Failed to load log: ${error}`}
            showError
          />
        )
      }
      {
        passQuery.error && (
          <ErrorAlert
            errorTitle='Failed to load passing log'
            errorText={`Failed to load passing log: ${error}`}
            showError
          />
        )
      }
      {isSuccess && passQuery.isSuccess && data && passQuery.data && <>
        <FormControlLabel control={<Switch checked={!showAll} onChange={e => setShowAll(!e.target.checked)} />} label={<>
          Hide log lines that also appear in passes
          <HelpTooltip text="If set, any lines in this log which also appear in passing logs are hidden.  Commonly changing values are removed before the comparison with the regex '[\/+0-9a-zA-Z]{10,}=+|[\-0-9a-fA-F \t]{16,}|[0-9a-fA-Fx]{8,}|[0-9]+'" />
        </>} />
        {chunks.map(chunk => (showAll || !chunk.alsoInPasses) ?
          <pre style={{ margin: 0, fontWeight: (!showAll || chunk.alsoInPasses) ? 'normal' : 'bold' }}>{chunk.lines.join('\n')}</pre> :
          <div style={{ fontSize: '90%', color: '#888', textDecoration: 'none' }}>+ {chunk.lines.length} lines</div>)}
      </>}
    </>
  );
}

export default LogPage;
