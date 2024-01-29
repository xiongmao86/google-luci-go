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

import { CircularProgress, Table } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';

import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { usePrpcServiceClient } from '@/common/hooks/prpc_query';
import { Machine } from '@/proto/infra/unifiedfleet/api/v1/models/machine.pb';
import {
  FleetClientImpl,
  ListMachinesRequest,
} from '@/proto/infra/unifiedfleet/api/v1/rpc/fleet.pb';

interface MachinesTableProps {
  machines: readonly Machine[];
}
export const MachinesTable = ({ machines }: MachinesTableProps) => {
  return (
    <>
      <Table></Table>
      <pre>
        <code>{JSON.stringify(machines, null, 2)}</code>
      </pre>
    </>
  );
};

export const ListMachinesPage = () => {
  const [filter, _setFilter] = useState('');
  const client = usePrpcServiceClient({
    host: 'ufs.api.cr.dev',
    ClientImpl: FleetClientImpl,
  });
  const machines = useQuery({
    ...client.ListMachines.query(
      ListMachinesRequest.fromPartial({
        pageSize: 50,
        filter: filter,
      }),
    ),
    refetchInterval: 60000,
  });

  if (machines.isLoading) {
    return <CircularProgress />;
  }
  if (machines.isError) {
    throw machines.error;
  }
  return <MachinesTable machines={machines.data.machines} />;
};

export const element = (
  // See the documentation for `<LoginPage />` for why we handle error this way.
  <RecoverableErrorBoundary key="list-machines-page">
    <ListMachinesPage />
  </RecoverableErrorBoundary>
);
