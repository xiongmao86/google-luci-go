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
import {
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
} from '@mui/material';

import { generateBuildUrl, BuildIdentifier, SWARMING_SERVER } from './shared';

export interface SessionInfo {
  sessionId?: string;
  builds?: BuildIdentifier[];
  dutNames?: string[];
}

interface AutorepairDialogProps {
  open: boolean;
  setOpen: Function;
  sessionInfo: SessionInfo;
}

export default function AutorepairDialog({
  open,
  setOpen,
  sessionInfo,
}: AutorepairDialogProps) {
  const handleClose = () => {
    setOpen(false);
  };

  return (
    <Dialog onClose={handleClose} open={open}>
      <DialogTitle>Running autorepair</DialogTitle>
      <DialogContent>
        <p>Autorepair has been triggered on the following devices:</p>
        <ul>
          {sessionInfo.builds?.map((b, i) => {
            const dutName = sessionInfo.dutNames ? sessionInfo.dutNames[i] : '';
            return (
              <li key={b.buildId}>
                <a
                  href={`/ui/fleet/labs/devices/${dutName}`}
                  target="_blank"
                  rel="noreferrer"
                >
                  {dutName}
                </a>
                :{' '}
                <a href={generateBuildUrl(b)} target="_blank" rel="noreferrer">
                  View in Milo
                </a>
              </li>
            );
          })}
        </ul>
        <p>
          (
          <a
            href={`https://${SWARMING_SERVER}/tasklist?f=admin-session:${sessionInfo.sessionId}`}
            target="_blank"
            rel="noreferrer"
          >
            View tasks in Swarming
          </a>
          )
        </p>
      </DialogContent>
      <DialogActions>
        <Button onClick={handleClose}>Got it</Button>
      </DialogActions>
    </Dialog>
  );
}
