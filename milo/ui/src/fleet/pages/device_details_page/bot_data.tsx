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

import { Alert, AlertTitle, Box, Link, Paper, Typography } from '@mui/material';

import CentralizedProgress from '@/clusters/components/centralized_progress/centralized_progress';
import { genFeedbackUrl } from '@/common/tools/utils';
import { FEEDBACK_BUGANIZER_BUG_ID } from '@/fleet/constants/feedback';
import { DEVICE_TASKS_SWARMING_HOST } from '@/fleet/utils/builds';
import { getErrorMessage } from '@/fleet/utils/errors';
import { useBotsClient } from '@/swarming/hooks/prpc_clients';

import { useBot } from './hooks';

export const BotData = ({
  dutId,
  swarmingHost = DEVICE_TASKS_SWARMING_HOST,
}: {
  dutId: string;
  swarmingHost?: string;
}) => {
  const client = useBotsClient(swarmingHost);
  const botData = useBot(client, dutId);

  if (botData.isError) {
    return (
      <Alert severity="error">
        {getErrorMessage(botData.error, 'list bots')}{' '}
      </Alert>
    );
  }
  if (botData.isLoading) {
    return (
      <div
        css={{
          width: '100%',
          margin: '24px 0px',
        }}
      >
        <CentralizedProgress />
      </div>
    );
  }
  if (!botData.botFound) {
    return (
      <Alert severity="warning">
        <AlertTitle>Bot not found!</AlertTitle>
        <p>
          Oh no! No bots were found for this device (<code>dut_id={dutId}</code>
          ).
        </p>
        <p>
          If you believe that the device should be associated to a bot, let us
          know by submitting your{' '}
          <Link
            href={genFeedbackUrl({
              bugComponent: FEEDBACK_BUGANIZER_BUG_ID,
              errMsg: `Bot not found for device: ${dutId}`,
            })}
            target="_blank"
          >
            feedback
          </Link>
          !
        </p>
      </Alert>
    );
  }

  const state = JSON.parse(botData.info?.state || '');
  return (
    <Box>
      <Typography variant="h5">State</Typography>
      <Paper elevation={1} sx={{ p: 2, mt: 1 }}>
        <pre>{JSON.stringify(state, null, 2)}</pre>
      </Paper>
    </Box>
  );
};
