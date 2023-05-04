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

import { CircularProgress, Link } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';

import { useAuthState, useGetAccessToken } from '../../../components/auth_state_provider';
import { ExpandableEntry, ExpandableEntryBody, ExpandableEntryHeader } from '../../../components/expandable_entry';
import { PrpcClientExt } from '../../../libs/prpc_client_ext';
import { StringPair } from '../../../services/common';
import { BotsRequest, BotsService, BotStatus, getBotStatus } from '../../../services/swarming';
import { BotStatusTable } from './bot_status_table';
import { BotTable } from './bot_table';

export interface MachinePoolSectionProps {
  readonly swarmingHost: string;
  readonly dimensions: readonly StringPair[];
}

export function MachinePoolSection({ swarmingHost, dimensions }: MachinePoolSectionProps) {
  const userIdentity = useAuthState().identity;
  const getAccessToken = useGetAccessToken();
  const [botListExpanded, setBotListExpanded] = useState(false);

  const req: BotsRequest = {
    limit: 1000,
    dimensions,
  };
  const { data, error } = useQuery({
    queryKey: [userIdentity, swarmingHost, BotsService.SERVICE, 'ListBots', req],
    queryFn: () => {
      const botsService = new BotsService(new PrpcClientExt({ host: swarmingHost }, getAccessToken));
      return botsService.ListBots(req);
    },
  });

  if (error) {
    throw error;
  }

  if (!data) {
    return (
      <>
        <h3>
          <Link href={swarmingHost}>Machine Pool</Link>
        </h3>
        <CircularProgress />
      </>
    );
  }

  const bots = data.items || [];

  const stats = {
    [BotStatus.Idle]: 0,
    [BotStatus.Busy]: 0,
    [BotStatus.Quarantined]: 0,
    [BotStatus.Dead]: 0,
    [BotStatus.Deleted]: 0,
  };
  for (const bot of bots) {
    const status = getBotStatus(bot);
    stats[status]++;
  }
  const totalBots = bots.length - stats[BotStatus.Deleted];

  return (
    <>
      <h3>
        <Link href={swarmingHost}>Machine Pool</Link>
      </h3>
      <BotStatusTable stats={stats} totalBots={totalBots} />
      <ExpandableEntry expanded={botListExpanded} onToggle={setBotListExpanded}>
        <ExpandableEntryHeader>Bots: {totalBots}</ExpandableEntryHeader>
        <ExpandableEntryBody ruler="none">
          <BotTable swarmingHost={swarmingHost} bots={bots} />
        </ExpandableEntryBody>
      </ExpandableEntry>
    </>
  );
}
