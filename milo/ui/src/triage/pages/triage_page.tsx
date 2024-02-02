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

import ChevronRightIcon from '@mui/icons-material/ChevronRight';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import SearchIcon from '@mui/icons-material/Search';
import {
  CircularProgress,
  IconButton,
  InputAdornment,
  Link,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TextField,
} from '@mui/material';
import { Fragment, useState } from 'react';

import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { usePrpcQuery } from '@/common/hooks/prpc_query';
import {
  ClustersClientImpl,
  QueryBugCoverageRequest,
  TestBugCoverage,
  TestBugCoverageCluster,
} from '@/proto/go.chromium.org/luci/analysis/proto/v1/clusters.pb';

interface ClusterTableRowProps {
  cluster: TestBugCoverageCluster;
}
const ClusterTableRow = ({ cluster }: ClusterTableRowProps) => {
  return (
    <TableRow>
      <TableCell>{cluster.exampleFailureReason}</TableCell>
      <TableCell>{cluster.totalFailures}</TableCell>
      <TableCell>
        {cluster.clusterAlgorithm.startsWith('rules-') ? (
          <Link href="#">b/{cluster.bugId.split('/')[1]}</Link>
        ) : (
          <Link href="#">File bug</Link>
        )}
      </TableCell>
      <TableCell>
        <Link
          href={`https://luci-analysis.appspot.com/p/chromeos/clusters/${cluster.clusterAlgorithm}/${cluster.clusterId}`}
          target="_blank"
        >
          Failure Cluster
        </Link>
      </TableCell>
    </TableRow>
  );
};

interface ClusterTableProps {
  clusters: readonly TestBugCoverageCluster[];
}

const ClusterTable = ({ clusters }: ClusterTableProps) => {
  return (
    <Table size="small">
      <TableHead>
        <TableRow>
          <TableCell>Example Failure Reason</TableCell>
          <TableCell>Failures</TableCell>
          <TableCell>Bugs</TableCell>
          <TableCell>Links</TableCell>
        </TableRow>
      </TableHead>
      <TableBody>
        {clusters.map((cluster) => (
          <ClusterTableRow
            cluster={cluster}
            key={cluster.clusterAlgorithm + cluster.clusterId}
          />
        ))}
      </TableBody>
    </Table>
  );
};

interface TestCoverageDetailsRowProps {
  test: TestBugCoverage;
}

const TestCoverageDetailsRow = ({ test }: TestCoverageDetailsRowProps) => {
  return (
    <TableRow>
      <TableCell></TableCell>
      <TableCell colSpan={100}>
        <div style={{ marginBottom: '10px', backgroundColor: '#fff' }}>
          <ClusterTable clusters={test.clusters} />
        </div>
      </TableCell>
    </TableRow>
  );
};

interface TestCoverageSummaryRowProps {
  test: TestBugCoverage;
  expanded: boolean;
  onExpand: () => void;
}

const TestCoverageSummaryRow = ({
  test,
  expanded,
  onExpand,
}: TestCoverageSummaryRowProps) => {
  const covered =
    parseInt(test.totalFailures) - parseInt(test.unassociatedFailures);
  const coverage = Math.round((covered / parseInt(test.totalFailures)) * 100);
  return (
    <TableRow hover onClick={() => onExpand()} sx={{ cursor: 'pointer' }}>
      <TableCell>
        <IconButton>
          {expanded ? <ExpandMoreIcon /> : <ChevronRightIcon />}
        </IconButton>
      </TableCell>
      <TableCell>{test.testId}</TableCell>
      <TableCell>{test.totalFailures}</TableCell>
      <TableCell>
        {coverage}% ({covered})
      </TableCell>
      <TableCell>
        <Link href="#">Testhaus</Link>
      </TableCell>
    </TableRow>
  );
};
interface TriageTableProps {
  tests: readonly TestBugCoverage[];
}
const TriageTable = ({ tests }: TriageTableProps) => {
  const [expanded, setExpanded] = useState({} as { [alert: string]: boolean });
  const [expandAll, setExpandAll] = useState(false);
  if (!tests) {
    return null;
  }
  const toggleExpandAll = () => {
    setExpanded(Object.fromEntries(tests.map((a) => [a.testId, !expandAll])));
    setExpandAll(!expandAll);
  };

  return (
    <Table size="small">
      <TableHead>
        <TableRow>
          <TableCell>
            <IconButton onClick={toggleExpandAll}>
              {expandAll ? <ExpandMoreIcon /> : <ChevronRightIcon />}
            </IconButton>
          </TableCell>
          <TableCell>Test</TableCell>
          <TableCell>Failures</TableCell>
          <TableCell>Bug Coverage</TableCell>
          <TableCell>Links</TableCell>
        </TableRow>
      </TableHead>
      <TableBody>
        {tests.map((test) => {
          // There should only be one builder, but we iterate the builders just in case.
          // It will result in some UI weirdness if there are ever more than one builder, but better
          // than not showing data.
          return (
            <Fragment key={test.testId}>
              <TestCoverageSummaryRow
                test={test}
                expanded={expanded[test.testId]}
                onExpand={() => {
                  const copy = { ...expanded };
                  copy[test.testId] = !copy[test.testId];
                  setExpanded(copy);
                }}
              />
              {expanded[test.testId] && <TestCoverageDetailsRow test={test} />}
            </Fragment>
          );
        })}
      </TableBody>
    </Table>
  );
};
export const TriagePage = () => {
  const [filter, setFilter] = useState('');

  const coverageQuery = usePrpcQuery({
    host: SETTINGS.luciAnalysis.host,
    ClientImpl: ClustersClientImpl,
    method: 'QueryBugCoverage',
    request: QueryBugCoverageRequest.fromPartial({
      project: 'chromeos',
      days: 7,
      failureFilter: filter,
    }),
    options: {
      refetchInterval: 5 * 60 * 1000,
    },
    insecure: true,
  });
  if (coverageQuery.isError) {
    throw coverageQuery.error;
  }
  return (
    <div>
      <h1>Triage</h1>
      <TextField
        id="input-with-icon-textfield"
        placeholder="Test ID Prefix to Triage"
        InputProps={{
          startAdornment: (
            <InputAdornment position="start">
              <SearchIcon />
            </InputAdornment>
          ),
        }}
        variant="outlined"
        fullWidth
        value={filter}
        onChange={(e) => setFilter(e.target.value)}
      />
      {coverageQuery.isLoading ? (
        <CircularProgress />
      ) : (
        <TriageTable tests={coverageQuery.data.tests} />
      )}
    </div>
  );
};

export const element = (
  // See the documentation for `<LoginPage />` for why we handle error this way.
  <RecoverableErrorBoundary key="triage-page">
    <TriagePage />
  </RecoverableErrorBoundary>
);
