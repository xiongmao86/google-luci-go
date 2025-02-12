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
import './groups_list.css';

import Alert from '@mui/material/Alert';
import AlertTitle from '@mui/material/AlertTitle';
import Box from '@mui/material/Box';
import CircularProgress from '@mui/material/CircularProgress';
import Typography from '@mui/material/Typography';
import { createTheme, ThemeProvider } from '@mui/material/styles';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';

import { useAuthServiceClient } from '@/authdb/hooks/prpc_clients';

interface GroupListingProps {
  name: string;
}

const theme = createTheme({
  typography: {
    h6: {
      color: 'black',
      margin: '0',
      padding: '0',
      fontSize: '1.17em',
      fontWeight: 'bold',
      paddingTop: '8px',
    },
  },
});

export function GroupListing({ name }: GroupListingProps) {
  const client = useAuthServiceClient();
  const [members, setMembers] = useState<string[]>();
  const [globs, setGlobs] = useState<string[]>();
  const [nested, setNested] = useState<string[]>();

  const { isLoading, isError, error } = useQuery({
    ...client.GetExpandedGroup.query({ name: name }),
    onSuccess: (response) => {
      setMembers(response?.members as string[]);
      setGlobs(response?.globs as string[]);
      setNested(response?.nested as string[]);
    },
    refetchOnWindowFocus: false,
  });
  if (isLoading) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center">
        <CircularProgress />
      </Box>
    );
  }

  if (isError) {
    return (
      <div className="section" data-testid="group-form-error">
        <Alert severity="error">
          <AlertTitle>Failed to load groups form </AlertTitle>
          <Box sx={{ padding: '1rem' }}>{`${error}`}</Box>
        </Alert>
      </div>
    );
  }

  return (
    <>
      <ThemeProvider theme={theme}>
        <Typography variant="h6">Members</Typography>
        <ul>
          {members?.map((member, i) => {
            return (
              <li key={i}>
                <Typography variant="body2">{member}</Typography>
              </li>
            );
          })}
        </ul>
        <Typography variant="h6">Globs</Typography>
        <ul>
          {globs?.map((glob, j) => {
            return (
              <li key={j}>
                <Typography variant="body2">{glob}</Typography>
              </li>
            );
          })}
        </ul>
        <Typography variant="h6">Nested Groups</Typography>
        <ul>
          {nested?.map((group, k) => {
            return (
              <li key={k}>
                <Typography variant="body2">{group}</Typography>
              </li>
            );
          })}
        </ul>
      </ThemeProvider>
    </>
  );
}
