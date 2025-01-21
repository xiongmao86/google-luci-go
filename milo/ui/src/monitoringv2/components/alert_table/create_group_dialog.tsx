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

import {
  Alert,
  Box,
  Button,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  TextField,
} from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';

import { useNotifyAlertsClient } from '@/monitoringv2/hooks/prpc_clients';
import { StructuredAlert } from '@/monitoringv2/util/alerts';
import { AnalyzeAlertsRequest } from '@/proto/go.chromium.org/luci/luci_notify/api/service/v1/alerts.pb';

import { AlertGroup } from '../alerts';

interface CreateGroupDialogProps {
  onClose: () => void;
  alerts: StructuredAlert[];
  createGroup: (group: AlertGroup) => void;
}

export const CreateGroupDialog = ({
  onClose,
  alerts,
  createGroup,
}: CreateGroupDialogProps) => {
  const notifyClient = useNotifyAlertsClient();
  const aiQuery = useQuery({
    ...notifyClient.AnalyzeAlerts.query(
      AnalyzeAlertsRequest.fromPartial({
        alerts: alerts.map((a) => ({
          name: `alerts/${encodeURIComponent(a.alert.key)}`,
          latestBuildId: a.alert.history[0]?.buildId,
        })),
      }),
    ),
  });
  const [name, setName] = useState('');
  const [statusMessage, setStatusMessage] = useState('');

  const alertKeys = alerts.map((a) => a.alert.key);

  // Use useEffect to update state when AI query succeeds
  useEffect(() => {
    if (aiQuery.isSuccess && aiQuery.data) {
      setName(aiQuery.data.title || 'Untitled Group');
      setStatusMessage(aiQuery.data.summary || 'Not yet investigated');
    }
  }, [aiQuery.data, aiQuery.isSuccess]);

  const group: AlertGroup = {
    id: new Date().toISOString(), // TODO(mwarton): replace with server generated id.
    name,
    statusMessage,
    bugs: [],
    alertKeys: alertKeys,
  };
  return (
    <Dialog open onClose={onClose}>
      <DialogTitle>
        Create group from {alertKeys.length} alert
        {alertKeys.length > 1 ? 's' : ''}
      </DialogTitle>
      <DialogContent>
        {aiQuery.isLoading && (
          <>
            <CircularProgress size={18} /> Generating name and description...
          </>
        )}
        {aiQuery.isError && (
          <Alert severity="warning">AI generation failed</Alert>
        )}
        <Box>
          <TextField
            label="Group name"
            sx={{ margin: '8px', width: '400px' }}
            value={name}
            onChange={(e) => setName(e.target.value)}
            disabled={aiQuery.isLoading}
          />
        </Box>
        <Box>
          <TextField
            multiline
            rows={4}
            label="Status message"
            sx={{ margin: '8px', width: '400px' }}
            value={statusMessage}
            onChange={(e) => setStatusMessage(e.target.value)}
            disabled={aiQuery.isLoading}
          />
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={() => onClose()}>Cancel</Button>
        <Button
          onClick={() => {
            createGroup(group);
            onClose();
          }}
        >
          Create
        </Button>
      </DialogActions>
    </Dialog>
  );
};
