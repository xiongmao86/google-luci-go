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

import './groups.css';

import Alert from '@mui/material/Alert';
import AlertTitle from '@mui/material/AlertTitle';
import Box from '@mui/material/Box';
import CircularProgress from '@mui/material/CircularProgress';
import TableContainer from '@mui/material/TableContainer';
import { useQuery } from '@tanstack/react-query';

import { useAuthServiceChangeLogsClient } from '@/authdb/hooks/prpc_clients';

interface GroupHistoryProps {
  name: string;
}

export function GroupHistory({ name }: GroupHistoryProps) {
  const client = useAuthServiceChangeLogsClient();

  const {
    isLoading,
    isError,
    error,
    data: response,
  } = useQuery({
    ...client.ListChangeLogs.query({
      target: `AuthGroup$${name}`,
      pageSize: 1,
      authDbRev: '0',
      pageToken: '',
    }),
    refetchOnWindowFocus: false,
  });

  console.log(response);
  if (isLoading) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center">
        <CircularProgress />
      </Box>
    );
  }

  if (isError) {
    return (
      <div className="section" data-testid="group-descendants-error">
        <Alert severity="error">
          <AlertTitle>Failed to load group descendants </AlertTitle>
          <Box sx={{ padding: '1rem' }}>{`${error}`}</Box>
        </Alert>
      </div>
    );
  }

  return (
    <>
      <TableContainer sx={{ p: 0 }}></TableContainer>
    </>
  );
}
