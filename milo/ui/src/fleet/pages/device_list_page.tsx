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
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';

import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { PageMeta } from '@/common/components/page_meta';
import { UiPage } from '@/common/constants/view';
import { usePrpcServiceClient } from '@/common/hooks/prpc_query';
import {
    FleetClientImpl,
    ListMachinesRequest,
    ListMachineLSEsRequest,
    ListDutStatesRequest,
    GetDeviceDataRequest,
} from '@/proto/infra/unifiedfleet/api/v1/rpc/fleet.pb';

export const DeviceListPage = () => {
    const [filter, setFilter] = useState('');
    const client = usePrpcServiceClient({
        host: 'staging.ufs.api.cr.dev',
        ClientImpl: FleetClientImpl,
    });
    const machines = useQuery({
        ...client.ListMachines.query(
            ListMachinesRequest.fromPartial({
                pageSize: 10,
                filter,
            }),
        ),
        refetchInterval: 60000,
    });

    const dutStates = useQuery({
        ...client.ListDutStates.query(
            ListDutStatesRequest.fromPartial({
                pageSize: 10,
                filter,
            }),
        ),
        refetchInterval: 60000,
    });

    const machineLSEs = useQuery({
        ...client.ListMachineLSEs.query(
            ListMachineLSEsRequest.fromPartial({
                pageSize: 10,
                filter,
            }),
        ),
        refetchInterval: 60000,
    });

    const deviceData = useQuery({
        ...client.GetDeviceData.query(
            GetDeviceDataRequest.fromPartial({
                deviceId: '0085bdbdbb514041_build247-m4:7',
            }),
        ),
        refetchInterval: 60000,
    });

    const RenderListQuery = ({ query, dataKey }) => {
        return query.isLoading ? (
            <CircularProgress />
        ) : query.isError ? (
            <Alert severity="error">
                <strong>{(query.error as Error).name}</strong>
                <span>{(query.error as Error).message}</span>
            </Alert>
        ) : (
            <table>
                <tr><th>{dataKey}</th></tr>
                {query.data![dataKey].map((d, i) => {
                    return (<tr><td>
                        {Object.keys(d).map(
                            (key) => (<>
                                <br />{ i + ". " } <strong>{ key }:</strong> {JSON.stringify(d[key])}
                            </>))
                        }
                    </td></tr>);
    })
}
            </table >
        );
    }

return (
    <>
        <PageMeta
            title="Streamlined Fleet UI"
            selectedPage={UiPage.FleetUI}
            project={'Fleet'}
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
        <strong>Sample GetDeviceData response:</strong>

        {JSON.stringify(deviceData.data)}

        <br /><br />
        <RenderListQuery
            query={dutStates}
            dataKey={'dutStates'}
        />
        <RenderListQuery
            query={machines}
            dataKey={'machines'}
        />
        <RenderListQuery
            query={machineLSEs}
            dataKey={'machineLSEs'}
        />
    </>
);
};

export function Component() {
    return (
        // See the documentation for `<LoginPage />` for why we handle error this
        // way.
        <RecoverableErrorBoundary key="fleet-device-list-page">
            <DeviceListPage />
        </RecoverableErrorBoundary>
    );
}
