// Copyright 2023 The LUCI Authors.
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

import LogoutIcon from '@mui/icons-material/Logout';
import { Avatar, Box, IconButton, styled, Tooltip } from '@mui/material';
import MuiAppBar from '@mui/material/AppBar';
import Toolbar from '@mui/material/Toolbar';

import { useAuthState } from '@/common/components/auth_state_provider';
import { AppDetails } from '@/common/layouts/app_bar/app_details';
import { AppMenu } from '@/common/layouts/app_bar/app_menu';
import { FeedbackButton } from '@/common/layouts/app_bar/feedback';
import { getLogoutUrl } from '@/common/tools/url_utils';

const ItemGroup = styled(Box)`
  display: flex;
  align-items: center;
  position: sticky;
`;

interface Props {
  open: boolean;
  handleSidebarChanged: (isOpen: boolean) => void;
}

export const FleetBar = ({ open, handleSidebarChanged }: Props) => {
  const authState = useAuthState();

  return (
    <MuiAppBar
      // Use static so the element occupies space so we can calculate its
      // height by measuring its parent. The height will be used to calculate
      // how much offset the next sticky item needs to avoid overlapping.
      //
      // The sticky behavior of the App bar is implemented by the parent.
      position="static"
      color="inherit"
    >
      <Toolbar variant="dense">
        {/* AppBar can grow wider than the viewport. Divide the items into left
         ** group and right group and make them sticky to ensure they always
         ** stay at the same place.
         */}
        <ItemGroup sx={{ left: 'calc(var(--accumulated-left) + 25px)' }}>
          <AppDetails open={open} handleSidebarChanged={handleSidebarChanged} />
        </ItemGroup>
        <Box sx={{ flexGrow: 1 }}></Box>
        <ItemGroup sx={{ right: 'calc(var(--accumulated-right) + 30px)' }}>
          <FeedbackButton />
          <AppMenu />
          <Avatar
            aria-label="avatar"
            sx={{ mx: 1 }}
            alt={authState.email}
            src={authState.picture}
          />
          <Tooltip title="Logout">
            <IconButton
              aria-label="Logout button"
              color="inherit"
              href={getLogoutUrl(
                location.pathname + location.search + location.hash,
              )}
            >
              <LogoutIcon />
            </IconButton>
          </Tooltip>
        </ItemGroup>
      </Toolbar>
    </MuiAppBar>
  );
};
