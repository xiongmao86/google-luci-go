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

import { Alert, Divider, Menu, MenuItem, Snackbar } from '@mui/material';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';

import { FileBugDialog } from '@/monitoringv2/components/file_bug_dialog/file_bug_dialog';
import { useNotifyAlertsClient } from '@/monitoringv2/hooks/prpc_clients';
import { Bug, TreeJson } from '@/monitoringv2/util/server_json';
import {
  BatchUpdateAlertsRequest,
  UpdateAlertRequest,
} from '@/proto/go.chromium.org/luci/luci_notify/api/service/v1/alerts.pb';

import { AlertGroup } from '../alerts';

interface SelectGroupMenuProps {
  anchorEl: HTMLElement | null;
  onClose: (group: AlertGroup | undefined) => void;
  groups: AlertGroup[];
}
export const SelectGroupMenu = ({
  anchorEl,
  onClose,
  groups,
}: SelectGroupMenuProps) => {
  const open = Boolean(anchorEl);

  return (
    <>
      <Menu
        id="basic-menu"
        anchorEl={anchorEl}
        open={open}
        onClose={() => onClose(undefined)}
      >
        {groups.map((group) => (
          <MenuItem
            key={group.id}
            onClick={(e) => {
              e.stopPropagation();
              onClose(group);
            }}
          >
            {group.name}
          </MenuItem>
        ))}
      </Menu>
    </>
  );
};
