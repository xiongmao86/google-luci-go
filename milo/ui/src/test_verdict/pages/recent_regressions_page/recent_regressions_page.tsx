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

import { Help, Search } from '@mui/icons-material';
import {
  Box,
  FormControl,
  InputAdornment,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TextField,
  Tooltip,
} from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';

import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { PageMeta } from '@/common/components/page_meta';
import { UiPage } from '@/common/constants/view';

import { Regression, RegressionGroupRow } from './regression_group_row';

export function RecentRegressionsPage() {
  const [prefix, setPrefix] = useState('');

  const { data, isLoading, isError, error } = useQuery({
    queryKey: ['regressions', prefix],
    queryFn: async () => {
      const req = fetch(
        `http://127.0.0.1:8800/test?p=${encodeURIComponent(prefix)}`,
      );
      return (await req).json();
    },
  });

  if (isError) {
    throw error;
  }

  const regressionGroups = data as ReadonlyArray<ReadonlyArray<Regression>>;

  return (
    <>
      <PageMeta
        selectedPage={UiPage.RecentRegressions}
        title="recent regressions"
        project="chromium"
      ></PageMeta>
      <Box
        sx={{
          display: 'grid',
          mx: 20,
          gridTemplateColumns: '1fr',
          marginTop: '20px',
        }}
      >
        <FormControl>
          <TextField
            value={'ID_PREFIX:' + prefix}
            onChange={(e) => {
              const newV = e.target.value.slice('ID_PREFIX:'.length);
              setPrefix(newV);
            }}
            variant="outlined"
            size="small"
            inputProps={{
              'data-testid': 'filter-input',
            }}
            InputProps={{
              startAdornment: (
                <InputAdornment position="start">
                  <Search />
                </InputAdornment>
              ),
            }}
            sx={{
              marginLeft: '-1px',
              '& .MuiOutlinedInput-notchedOutline': {
                borderTopLeftRadius: 0,
                borderBottomLeftRadius: 0,
              },
            }}
          />
        </FormControl>
      </Box>
      {!isLoading && (
        <Box sx={{ mt: 5 }}>
          <Table
            sx={{
              '& thead': {
                backgroundColor: 'var(--block-background-color)',
              },
              '& tbody tr:nth-of-type(2n)': {
                backgroundColor: 'var(--block-background-color)',
              },
              '& td:nth-of-type(-n + 7)': {
                width: '1px',
                whiteSpace: 'nowrap',
              },
              '& td:nth-of-type(4),& td:nth-of-type(5),& td:nth-of-type(6),& td:nth-of-type(7)':
                {
                  fontWeight: 'bold',
                },
              '& td:nth-of-type(8)': {
                color: 'var(--failure-color)',
                fontWeight: 'bold',
              },
              '& td:nth-of-type(9)': {
                color: 'var(--warning-color)',
                fontWeight: 'bold',
              },
              '& td:nth-of-type(10)': {
                color: 'var(--success-color)',
                fontWeight: 'bold',
              },
              '& th .MuiSvgIcon-root': {
                verticalAlign: 'text-bottom',
              },
            }}
          >
            <TableHead>
              <TableRow>
                <TableCell rowSpan={2}>Start time</TableCell>
                <TableCell rowSpan={2}>Branch</TableCell>
                <TableCell rowSpan={2}>Blamelist</TableCell>
                <TableCell rowSpan={2}>Test Variant Count</TableCell>
                <TableCell colSpan={3} align="center">
                  Avg Failure Rate
                  <Tooltip title="The avg of the avg verdict failure rate of the test variants in the segments">
                    <Help fontSize="small" />
                  </Tooltip>
                </TableCell>
                <TableCell colSpan={3} align="center">
                  Failure Rate Increase
                  <Tooltip
                    title={
                      'The number of test variants in the group with a failure rate increase during this regression in the specified range.' +
                      ' This is useful for gauging the impact of this regression.'
                    }
                  >
                    <Help fontSize="small" />
                  </Tooltip>
                </TableCell>
                <TableCell rowSpan={2}>
                  Before Status
                  <Tooltip
                    title={
                      'The ratio of test variants in the group that are failing (red, >95% recent failure rate),' +
                      ' have mixed results (yellow, 5~95% recent failure rate), or passing (green, <5% recent failure rate) before the changepoint.'
                    }
                  >
                    <Help fontSize="small" />
                  </Tooltip>
                </TableCell>
                <TableCell rowSpan={2}>
                  After Status
                  <Tooltip
                    title={
                      'The ratio of test variants in the group that are still failing (red, >95% recent failure rate),' +
                      ' have mixed results (yellow, 5~95% recent failure rate), or have been fixed (green, <5% recent failure rate) after the changepoint.'
                    }
                  >
                    <Help fontSize="small" />
                  </Tooltip>
                </TableCell>
                <TableCell rowSpan={2}>
                  Current Status
                  <Tooltip
                    title={
                      'The ratio of test variants in the group that are still failing (red, >95% recent failure rate),' +
                      ' have mixed results (yellow, 5~95% recent failure rate), or have been fixed (green, <5% recent failure rate).' +
                      ' This is useful for determining whether this regression has been fixed'
                    }
                  >
                    <Help fontSize="small" />
                  </Tooltip>
                </TableCell>
                <TableCell rowSpan={2}>
                  Details
                  <Tooltip
                    title={
                      'View the historical segments of all the test variants in this regression.'
                    }
                  >
                    <Help fontSize="small" />
                  </Tooltip>
                </TableCell>
                <TableCell rowSpan={2}>Sample Test ID</TableCell>
              </TableRow>
              <TableRow>
                <TableCell>Before</TableCell>
                <TableCell>After</TableCell>
                <TableCell>Delta</TableCell>
                <TableCell
                  sx={{
                    color: 'var(--failure-color)',
                  }}
                >
                  {'>50%'}
                </TableCell>
                <TableCell sx={{ color: 'var(--warning-color)' }}>
                  {'20~50%'}
                </TableCell>
                <TableCell
                  sx={{
                    color: 'var(--success-color)',
                  }}
                >
                  {'<20%'}
                </TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {regressionGroups.map((g, i) => (
                <RegressionGroupRow key={i} regressionGroup={g} />
              ))}
              {/* <RegressionRow
              startTime="2023-12-12 12:00"
              branchRef="refs/heads/main"
              blamelist="14300..14128"
              failureDelta={{ large: 34, medium: 4, small: 2 }}
              currentFailureRate={{ large: 35, medium: 5, small: 0 }}
              sampleTestId="...FaceGazeTest.BrowDownGesture"
            />
            <RegressionRow
              startTime="2023-12-11 08:00"
              branchRef="refs/heads/main"
              blamelist="14011..14001"
              failureDelta={{ large: 0, medium: 12, small: 0 }}
              currentFailureRate={{ large: 0, medium: 12, small: 2 }}
              sampleTestId="...BFCachePolicyBrowserTest.CacheFlushed/All.0"
            />
            <RegressionRow
              startTime="2023-12-10 06:00"
              branchRef="refs/heads/main"
              blamelist="13900..13128"
              failureDelta={{ large: 15, medium: 12, small: 0 }}
              currentFailureRate={{ large: 0, medium: 0, small: 27 }}
              sampleTestId="...HIDDetectionScreenChromeboxTest.NoDevicesConnected/All.1"
            />
            <RegressionRow
              startTime="2023-12-10 05:00"
              branchRef="refs/heads/main"
              blamelist="13766..13112"
              failureDelta={{ large: 10, medium: 0, small: 0 }}
              currentFailureRate={{ large: 10, medium: 0, small: 0 }}
              sampleTestId="...JITPolicyTest.JitDomainTest/DefaultDisabled.0"
            />
            <RegressionRow
              startTime="2023-12-09 07:00"
              branchRef="refs/heads/main"
              blamelist="12106..12058"
              failureDelta={{ large: 0, medium: 0, small: 120 }}
              currentFailureRate={{ large: 120, medium: 0, small: 0 }}
              sampleTestId="...CaptureHandleBrowserTest.EmptyCaptureHandleConfigMeansCaptureHandleNotExposed"
            />
            <RegressionRow
              startTime="2023-12-08 12:00"
              branchRef="refs/heads/main"
              blamelist="11300..11128"
              failureDelta={{ large: 110, medium: 52, small: 0 }}
              currentFailureRate={{ large: 0, medium: 20, small: 162 }}
              sampleTestId="...AccessibilityCommonTest.ToggleFeatures/AllChannels.3"
            />
            <RegressionRow
              startTime="2023-12-08 17:00"
              branchRef="refs/heads/main"
              blamelist="11159..11100"
              failureDelta={{ large: 73, medium: 60, small: 13 }}
              currentFailureRate={{ large: 60, medium: 70, small: 16 }}
              sampleTestId="...OCSPBrowserTest.TestHTTPSOCSPRevokedStapled"
            />
            <RegressionRow
              startTime="2023-12-06 12:00"
              branchRef="refs/heads/main"
              blamelist="11052..11036"
              failureDelta={{ large: 10, medium: 2, small: 0 }}
              currentFailureRate={{ large: 10, medium: 2, small: 0 }}
              sampleTestId="...TabManagerTest.UrgentFastShutdownSharedTabProcess"
            />
            <RegressionRow
              startTime="2023-12-06 19:00"
              branchRef="refs/heads/main"
              blamelist="10626..10610"
              failureDelta={{ large: 233, medium: 50, small: 0 }}
              currentFailureRate={{ large: 0, medium: 0, small: 283 }}
              sampleTestId="...ZoomControllerBrowserTest.ErrorPagesCanZoom"
            />
            <RegressionRow
              startTime="2023-12-05 17:00"
              branchRef="refs/heads/main"
              blamelist="10601..10553"
              failureDelta={{ large: 0, medium: 4, small: 99 }}
              currentFailureRate={{ large: 99, medium: 4, small: 0 }}
              sampleTestId="...FeedbackTest.ExtraDiagnostics"
            /> */}
            </TableBody>
          </Table>
        </Box>
      )}
    </>
  );
}

export const element = (
  // See the documentation for `<LoginPage />` for why we handle error this way.
  <RecoverableErrorBoundary key="recent-regressions">
    <RecentRegressionsPage />
  </RecoverableErrorBoundary>
);
