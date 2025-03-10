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

import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';

import {
  BotsRequest,
  BotTasksRequest,
  SortQuery,
  StateQuery,
  TaskResultResponse,
} from '@/proto/go.chromium.org/luci/swarming/proto/api_v2/swarming.pb';
import { useBotsClient } from '@/swarming/hooks/prpc_clients';

export const BOT_NOT_FOUND = '_BOT_NOT_FOUND';

export const useTasks = ({
  dutId,
  limit,
  cursor,
  swarmingHost,
}: {
  dutId: string;
  limit: number;
  cursor: string;
  swarmingHost: string;
}): {
  botId: string | undefined;
  tasks: readonly TaskResultResponse[] | undefined;
  nextPageToken: string;
  error: unknown;
  isError: boolean;
  isLoading: boolean;
} => {
  const client = useBotsClient(swarmingHost);
  const [botId, setBotId] = useState<string | undefined>(undefined);

  // Fetch the first bot associated to the given `dut_id`.
  const botQuery = useQuery({
    ...client.ListBots.query(
      BotsRequest.fromPartial({
        limit: 1,
        dimensions: [{ key: 'dut_id', value: dutId }],
      }),
    ),
    refetchInterval: 60000,
  });

  // Update the `botId` when the bots query completes without error.
  useEffect(() => {
    if (botId === undefined && !botQuery.isError && !botQuery.isLoading) {
      const bots = botQuery.data.items;
      setBotId(bots.length ? bots[0].botId : BOT_NOT_FOUND);
    }
  }, [botId, setBotId, botQuery]);

  // Fetch tasks for the associated bot.
  const tasksQuery = useQuery({
    ...client.ListBotTasks.query(
      BotTasksRequest.fromPartial({
        botId: botId,
        limit: limit,
        cursor: cursor,
        state: StateQuery.QUERY_ALL,
        sort: SortQuery.QUERY_STARTED_TS,
      }),
    ),
    refetchInterval: 60000,
    // The query will not execute until `botId` is available.
    enabled: !!botId,
  });

  return {
    botId,
    tasks: tasksQuery.data?.items,
    nextPageToken: tasksQuery.data?.cursor || '',
    error: botQuery.error || tasksQuery.error,
    isError: botQuery.isError || tasksQuery.isError,
    isLoading: botQuery.isLoading || tasksQuery.isLoading,
  };
};
