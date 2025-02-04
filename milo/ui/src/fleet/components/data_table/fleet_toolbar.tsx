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

import BuildIcon from '@mui/icons-material/Build';
import {
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
} from '@mui/material';
import {
  GridRowSelectionModel,
  GridToolbarContainer,
  GridToolbarExport,
} from '@mui/x-data-grid';
import { GridApiCommunity } from '@mui/x-data-grid/internals';
import React, { useState } from 'react';
import { v4 as uuidv4 } from 'uuid';

import { useBuildsClient } from '@/build/hooks/prpc_clients';
import {
  BatchRequest,
  BatchRequest_Request,
  BatchResponse,
} from '@/proto/go.chromium.org/luci/buildbucket/proto/builds_service.pb';

import { ColumnsButton } from './columns_button';

// Based on: https://source.chromium.org/chromium/infra/infra_superproject/+/main:infra/go/src/infra/libs/skylab/buildbucket/bb.go;l=26
const TASK_PRIORITY = 4;

const PROD_BUILDER = {
  project: 'chromeos',
  bucket: 'labpack_runner',
  builder: 'repair',
};

// When calling Buildbucket dev, the typical builders we run autorepair against
// don't exist, so we test against a fake builder that should run a no op.
const DEV_BUILDER = {
  project: 'infra',
  bucket: 'ci',
  builder: 'linux-rel-buildbucket',
};

// Check if we're using the dev version of build bucket to adjust the RPC to
// go through properly.
// TODO: Find out if there's a better pattern for this besides hardcoding
// build bucket dev's project name.
const IS_BUILD_BUCKET_DEV =
  SETTINGS.buildbucket.host.includes('cr-buildbucket-dev');

interface BuildIdentifiers {
  project?: string;
  bucket?: string;
  builder?: string;
  buildId?: string;
}

// Note that this is different from SETTINGS.milo.host or the host of the
// current server because we are looking for the frontend associated with
// our current SETTINGS.buildbucket.host config.
const MILO_SERVER = IS_BUILD_BUCKET_DEV
  ? 'luci-milo-dev.appspot.com'
  : 'ci.chromium.org';

const SWARMING_SERVER = IS_BUILD_BUCKET_DEV
  ? 'chromium-swarm-dev.appspot.com'
  : 'chromeos-swarming.appspot.com';

export function generateBuildUrl({
  project,
  bucket,
  builder,
  buildId,
}: BuildIdentifiers) {
  return `https://${MILO_SERVER}/p/${project}/builders/${bucket}/${builder}/b${buildId}`;
}

export interface FleetToolbarProps {
  gridRef: React.MutableRefObject<GridApiCommunity>;
  gridSelection: GridRowSelectionModel;
}

/**
 * Custom data table toolbar styled for Fleet's expected usage.
 */
export function FleetToolbar({ gridRef, gridSelection }: FleetToolbarProps) {
  return (
    <GridToolbarContainer>
      {gridSelection.length ? (
        // TODO: It's a coincidence that Id for the Fleet Console is the same as
        // dut_name. We should fix this to explicitly translate our grid IDs
        // into dut_names.
        <Autorepair
          selectedDutNames={gridSelection.map((rowId) => `${rowId}`)}
        />
      ) : (
        <></>
      )}
      <GridToolbarExport printOptions={{ disableToolbarButton: true }} />
      <Box sx={{ flexGrow: 1 }} />
      <ColumnsButton gridRef={gridRef} />
    </GridToolbarContainer>
  );
}

export function autorepairRequestsFromDuts(
  dutNames: string[],
  sessionId: string,
): BatchRequest_Request[] {
  // Combine all build requests into one Swarming view using a session ID.

  const builder = IS_BUILD_BUCKET_DEV ? DEV_BUILDER : PROD_BUILDER;

  return dutNames.map((dutName) => {
    // Avoid matching dut_name on Buildbucket dev because duts do not exist
    // on dev.
    const dimensions = IS_BUILD_BUCKET_DEV
      ? []
      : [
          {
            key: 'dut_name',
            value: `${dutName}`,
          },
        ];

    return BatchRequest_Request.fromPartial({
      scheduleBuild: {
        requestId: `${sessionId}-${dutName}`,
        builder,
        priority: TASK_PRIORITY,
        dimensions,
        tags: [
          {
            key: 'dut-name',
            value: `${dutName}`,
          },
          {
            key: 'admin-session',
            value: sessionId,
          },
          {
            key: 'task',
            value: 'recovery',
          },
          {
            key: 'client',
            value: 'fleet-console',
          },
          {
            key: 'version',
            value: 'prod',
          },
          {
            key: 'qs_account',
            value: 'unmanaged_p0',
          },
        ],
      },
    });
  });
}

export function extractBuildIdentifiers(
  builds: BatchResponse,
): BuildIdentifiers[] {
  return builds.responses.map(({ scheduleBuild }) => ({
    ...scheduleBuild?.builder,
    buildId: scheduleBuild?.id,
  }));
}

interface AutorepairProps {
  selectedDutNames: string[];
}

export function Autorepair({ selectedDutNames }: AutorepairProps) {
  const bbClient = useBuildsClient();
  const [open, setOpen] = useState(false);
  const [sessionInfo, setSessionInfo] = useState({});

  const runAutorepair = async () => {
    const sessionId = uuidv4();

    const resp = await bbClient.Batch(
      BatchRequest.fromPartial({
        requests: autorepairRequestsFromDuts(selectedDutNames, sessionId),
      }),
    );

    setSessionInfo({
      sessionId,
      builds: extractBuildIdentifiers(resp),
      dutNames: selectedDutNames,
    });
    setOpen(true);

    return;
  };

  return (
    <>
      <Button
        color="primary"
        size="small"
        startIcon={<BuildIcon />}
        onClick={runAutorepair}
      >
        Run autorepair
      </Button>
      <AutorepairDialog
        sessionInfo={sessionInfo}
        open={open}
        setOpen={setOpen}
      />
    </>
  );
}

interface SessionInfo {
  sessionId?: string;
  builds?: BuildIdentifiers[];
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
            View all tasks in Swarming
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
