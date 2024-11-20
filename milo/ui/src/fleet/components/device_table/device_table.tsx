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

import { useQuery } from '@tanstack/react-query';
import * as React from 'react';

import { useFleetConsoleClient } from '@/fleet/hooks/prpc_clients';
import {
  ListDevicesRequest,
  Device,
  DeviceType,
  DeviceState,
} from '@/proto/infra/fleetconsole/api/fleetconsolerpc/service.pb';

import { DataTable, generateColDefs } from '../data_table';

const PAGE_SIZE = 25;

function processDeviceData({ devices }: { devices: readonly Device[] }): {
  columns: string[];
  rows: Record<string, string>[];
} {
  const rows: Record<string, string>[] = [];
  const columns: string[] = [
    'id',
    'dutId',
    'dutType',
    'dutState',
    'dutHost',
    'dutPort',
  ];

  devices.forEach((device) => {
    const row: Record<string, string> = {
      id: device.id,
      dutId: device.dutId,
      dutType: DeviceType[device.type],
      dutState: DeviceState[device.state],
      dutHost: device.address?.host || '',
      dutPort: String(device.address?.port) || '',
    };

    if (device.deviceSpec) {
      device.deviceSpec.labels;
      for (const label of Object.keys(device.deviceSpec.labels)) {
        // TODO: should be discussed how to show multiple values
        row[label] = device.deviceSpec.labels[label].values[0];
        if (!columns.includes(label)) {
          columns.push(label);
        }
      }
    }

    rows.push(row);
  });

  return { columns, rows };
}

export function DeviceTable() {
  const [nextPageTokens, setNextPageTokens] = React.useState<{
    [page: number]: string;
  }>({});
  const [paginationModel, setPaginationModel] = React.useState({
    page: 0,
    pageSize: PAGE_SIZE,
  });

  const client = useFleetConsoleClient();
  const { data, isLoading, isError, error } = useQuery(
    client.ListDevices.query(
      ListDevicesRequest.fromPartial({
        pageSize: paginationModel.pageSize,
        pageToken: nextPageTokens[paginationModel.page - 1],
      }),
    ),
  );

  if (isError) {
    throw error;
  }

  const { devices = [], nextPageToken = '' } = data || {};
  const { columns, rows } = processDeviceData({ devices });

  return (
    <DataTable
      nextPageToken={nextPageToken}
      isLoading={isLoading}
      nextPageTokens={nextPageTokens}
      setNextPageTokens={setNextPageTokens}
      paginationModel={paginationModel}
      setPaginationModel={setPaginationModel}
      columns={generateColDefs(columns)}
      rows={rows}
    />
  );
}
