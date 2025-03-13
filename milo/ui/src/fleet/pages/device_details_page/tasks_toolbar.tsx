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

import { Settings } from '@mui/icons-material';
import { Box, DialogContent } from '@mui/material';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import DialogTitle from '@mui/material/DialogTitle';
import {
  GridSlots,
  GridToolbarContainer,
  PropsFromSlot,
} from '@mui/x-data-grid';
import { useMemo, useState } from 'react';

import { colors } from '@/fleet/theme/colors';
import { BotInfo } from '@/proto/go.chromium.org/luci/swarming/proto/api_v2/swarming.pb';

const BotInfoDialog = ({ bot }: { bot: BotInfo }) => {
  const [open, setOpen] = useState(false);
  const prettyState = useMemo(
    // Parse then stringify again to add space delimiters.
    () => JSON.stringify(JSON.parse(bot.state), null, 4),
    [bot],
  );

  return (
    <Box sx={{ mt: '0', mb: '1rem' }}>
      <Button
        variant="outlined"
        onClick={() => setOpen(true)}
        startIcon={<Settings />}
      >
        Bot info
      </Button>

      <Dialog maxWidth="lg" open={open} onClose={() => setOpen(false)}>
        <DialogTitle sx={{ backgroundColor: colors.grey[100] }}>
          ID: {bot.botId}
        </DialogTitle>
        <DialogContent>
          <h3>State:</h3>
          <pre>{prettyState}</pre>
        </DialogContent>
      </Dialog>
    </Box>
  );
};

export const TasksToolbar = ({ bot }: PropsFromSlot<GridSlots['toolbar']>) => {
  return (
    <GridToolbarContainer>
      <BotInfoDialog bot={bot} />
    </GridToolbarContainer>
  );
};
