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
import { ChromePlatformsTable } from '@/fleet/components/chrome_platforms_table';
import {
  FleetClientImpl,
  ListChromePlatformsRequest,
} from '@/proto/infra/unifiedfleet/api/v1/rpc/fleet.pb';

export const ListMachinesPage = () => {
  const [filter, setFilter] = useState('');
  const client = usePrpcServiceClient({
    host: 'ufs.api.cr.dev',
    ClientImpl: FleetClientImpl,
  });
  const platforms = useQuery({
    ...client.ListChromePlatforms.query(
      ListChromePlatformsRequest.fromPartial({
        pageSize: 50,
        filter,
      }),
    ),
    refetchInterval: 60000,
  });

  return (
    <>
      <PageMeta
        title="UFS - Chrome Platforms"
        selectedPage={UiPage.UFSChromePlatforms}
        project={'chromeos'}
      />
      <TextField
        id="input-with-icon-textfield"
        placeholder="Filter Chrome Platforms"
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
      {platforms.isLoading ? (
        <CircularProgress />
      ) : platforms.isError ? (
        <Alert severity="error">
          <strong>{(platforms.error as Error).name}</strong>
          <span>{(platforms.error as Error).message}</span>
        </Alert>
      ) : (
        <ChromePlatformsTable platforms={platforms.data.chromePlatforms} />
      )}
    </>
  );
};

export const element = (
  // See the documentation for `<LoginPage />` for why we handle error this way.
  <RecoverableErrorBoundary key="list-machines-page">
    <ListMachinesPage />
  </RecoverableErrorBoundary>
);
