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

import { DecoratedClient } from '@/common/hooks/prpc_query';
import {
  BotsClientImpl,
  BotsRequest,
} from '@/proto/go.chromium.org/luci/swarming/proto/api_v2/swarming.pb';

export const useBotId = (
  client: DecoratedClient<BotsClientImpl>,
  dutId: string,
): {
  botId: string | undefined;
  error: unknown;
  isError: boolean;
  isLoading: boolean;
} => {
  const [botId, setBotId] = useState<string | undefined>(undefined);
  const { data, error, isError, isLoading } = useQuery({
    ...client.ListBots.query(
      BotsRequest.fromPartial({
        dimensions: [{ key: 'dut_id', value: dutId }],
        limit: 1, // Only fetch one bot.
      }),
    ),
    refetchInterval: 60000,
  });

  useEffect(() => {
    if (botId === undefined && !isError && !isLoading) {
      // Set an empty string to signal missing bot info.
      setBotId(data.items.length ? data.items[0].botId : '');
    }
  }, [data, botId, setBotId, isError, isLoading]);

  return { botId, error, isError, isLoading };
};
