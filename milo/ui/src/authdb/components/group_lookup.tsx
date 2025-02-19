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
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableContainer from '@mui/material/TableContainer';
import TableRow from '@mui/material/TableRow';
import Typography from '@mui/material/Typography';
import { useQuery } from '@tanstack/react-query';

import { useAuthServiceGroupsClient } from '@/authdb/hooks/prpc_clients';
import { PrincipalKind, Subgraph } from '@/proto/go.chromium.org/luci/auth_service/api/rpcpb/groups.pb';
interface GroupLookupProps {
  name: string;
}

export function GroupLookup({ name }: GroupLookupProps) {
  const client = useAuthServiceGroupsClient();
  const principalReq = {
    name: name,
    kind: PrincipalKind.GROUP,
  };
  const {
    isLoading,
    isError,
    error,
    data: response,
  } = useQuery({
    ...client.GetSubgraph.query({ principal: principalReq }),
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
      <div className="section" data-testid="group-listing-error">
        <Alert severity="error">
          <AlertTitle>Failed to load group lookup </AlertTitle>
          <Box sx={{ padding: '1rem' }}>{`${error}`}</Box>
        </Alert>
      </div>
    );
  }

  const interpretLookupResults = (subgraph: Subgraph) => {
    // Note: the principal is always represented by nodes[0] per API guarantee.
    const nodes = subgraph.nodes;
    const principalNode = nodes[0]
    const principal = principalNode.principal;
  
  
    let includers = new Map();
    const getIncluder = (groupName: string) => {
      if (!includers.has(groupName)) {
        includers.set(groupName, {
          'name': groupName,
          'href': common.getLookupURL(groupName),
          'includesDirectly': false,
          'includesViaGlobs': [],
          'includesIndirectly': [],
        });
      }
      return includers.get(groupName);
    }
  
    const enumeratePaths = (current, visitCallback) => {
      visitCallback(current);
      const lastNode = current[current.length - 1];
      if (lastNode.includedBy) {
        lastNode.includedBy.forEach(idx => {
          const node = nodes[idx];
          console.assert(current.indexOf(node) == -1);  // no cycles!
          current.push(node);
          enumeratePaths(current, visitCallback);
          current.pop();
        });
      }
    }
  
    const visitor = (path) => {
      console.assert(path.length > 0);
      console.assert(path[0] === principalNode);
      if (path.length == 1) {
        return;  // the trivial [principal] path
      }
  
      const lastNode = path[path.length - 1];
      if (lastNode.principal.kind != 'GROUP') {
        return;  // we are only interested in examining groups; skip GLOBs
      }
  
      let groupIncluder = getIncluder(lastNode.principal.name);
      if (path.length == 2) {
        // The entire path is 'principalNode -> lastNode', meaning group
        // 'last' includes the principal directly.
        groupIncluder.includesDirectly = true;
      } else if (path.length == 3 && path[1].principal.kind == 'GLOB') {
        // The entire path is 'principalNode -> GLOB -> lastNode', meaning
        // 'last' includes the principal via the GLOB.
        groupIncluder.includesViaGlobs.push(
          common.stripPrefix('user', path[1].principal.name)
        );
      } else {
        // Some arbitrarily long indirect inclusion path. Just record all
        // group names in it (skipping GLOBs). Skip the root principal
        // itself (path[0]) and the currrently analyzed node (path[-1]);
        // it's not useful information as it's the same for all paths.
        let groupNames = [];
        for (let i = 1; i < path.length - 1; i++) {
          if (path[i].principal.kind == 'GROUP') {
            groupNames.push(path[i].principal.name);
          }
        }
        groupIncluder.includesIndirectly.push(groupNames);
      }
    }
  
    const summary = interpretLookupResults(response)

  return (
    <>
      <TableContainer sx={{ p: 0 }}>
        <Table data-testid="listing-table">
          <TableBody>
            <TableRow>
              <TableCell sx={{ pt: 0 }}>
                <Typography variant="h6">Directly included by</Typography>
              </TableCell>
            </TableRow>
            <TableRow>
              <TableCell sx={{ pt: 0 }}>
                <span>Groups</span>
              </TableCell>
            </TableRow>
            <TableRow>
              <TableCell>
                <Typography variant="h6">Indirectly included by</Typography>
              </TableCell>
            </TableRow>
            <TableRow>
              <TableCell sx={{ pt: 0 }}>
                <span>Groups</span>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </TableContainer>
    </>
  );
}
