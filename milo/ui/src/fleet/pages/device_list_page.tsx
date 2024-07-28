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

import SearchIcon from '@mui/icons-material/Search';
import {
    Alert,
    CircularProgress,
    InputAdornment,
    TextField,
} from '@mui/material';
import Table from '@mui/material/Table';
import TableCell from '@mui/material/TableCell';
import TableBody from '@mui/material/TableBody';
import TableHead from '@mui/material/TableHead';
import TableRow from '@mui/material/TableRow';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';

import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { PageMeta } from '@/common/components/page_meta';
import { UiPage } from '@/common/constants/view';
import { usePrpcServiceClient } from '@/common/hooks/prpc_query';
import { Machine, chromeOSDeviceTypeToJSON, } from "@/proto/infra/unifiedfleet/api/v1/models/machine.pb";
import { stateToJSON } from "@/proto/infra/unifiedfleet/api/v1/models/state.pb";

import {
    FleetClientImpl,
    ListMachinesRequest,
} from '@/proto/infra/unifiedfleet/api/v1/rpc/fleet.pb';
import {
    DeviceLeaseServiceClientImpl,
} from '@/proto/chromiumos/test/api/device_manager_service.pb';

export const DeviceListPage = () => {
    const [filter, setFilter] = useState('');
    const dmClient = usePrpcServiceClient({
        host: 'localhost:8800',
        insecure: true,
        ClientImpl: DeviceLeaseServiceClientImpl,
    });
    const ufsClient = usePrpcServiceClient({
        host: 'staging.ufs.api.cr.dev',
        ClientImpl: FleetClientImpl,
        additionalHeaders: { 'namespace': 'os' },
    });

    const machines = useQuery({
        ...ufsClient.ListMachines.query(
            ListMachinesRequest.fromPartial({
                pageSize: 100,
                filter,
            }),
        ),
        refetchInterval: 60000,
    });


    return (
        <>
            <PageMeta
                title="Streamlined Fleet UI"
                selectedPage={UiPage.FleetUI}
                project={'Fleet'}
                disableSidebar={true}
            />
            <TextField
                id="input-with-icon-textfield"
                placeholder="Filter"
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
            {machines.isLoading ? (
                <CircularProgress />
            ) : machines.isError ? (
                <Alert severity="error">
                    <strong>{(machines.error as Error).name}</strong>
                    <span>{(machines.error as Error).message}</span>
                </Alert>
            ) : (
                <DeviceTable devices={machines.data?.machines} />
            )}
        </>
    );
};

interface DeviceTableProps {
    readonly devices: Machine[];
}

function DeviceTable({devices}: DeviceTableProps) {
    return <Table
            className="device-list-table"
            size="small"
            data-testid="device-list-table"
        >
            <TableHead>
                <TableRow>
                    <TableCell>Name</TableCell>
                    <TableCell>Location</TableCell>
                    <TableCell>Device Type</TableCell>
                    <TableCell>Realm</TableCell>
                    <TableCell>Resource State</TableCell>
                    <TableCell>Update Time</TableCell>
                </TableRow>
            </TableHead>
            <TableBody>
            {devices?.map((d, i) => (
                <TableRow
                    key={i}
                >
                    <TableCell align="left">{d.name}</TableCell>
                    <TableCell align="left"><RenderJsonAsLines obj={d.location} /></TableCell>
                    <TableCell align="left">{d.chromeosMachine ? chromeOSDeviceTypeToJSON(d.chromeosMachine.deviceType) : ''}</TableCell>
                    <TableCell align="left">{d.realm}</TableCell>
                    <TableCell align="left">{stateToJSON(d.resourceState)}</TableCell>
                    <TableCell align="left">{d.updateTime}</TableCell>
                </TableRow>
            ))}
            </TableBody>
        </Table>;
}

function RenderJsonAsLines({obj}: {obj: Object}) {
    return <>
        {Object.keys(obj).map(
            (key) => (<>
                <br /><strong>{ key }:</strong> {JSON.stringify(obj[key])}
            </>))
        }
    </>;
}

export function Component() {
    return (
        // See the documentation for `<LoginPage />` for why we handle error this
        // way.
        <RecoverableErrorBoundary key="fleet-device-list-page">
            <DeviceListPage />
        </RecoverableErrorBoundary>
    );
}
