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

import { UseQueryOptions, useQueries } from '@tanstack/react-query';

import {
  useAuthState,
  useGetAccessToken,
} from '@/common/components/auth_state_provider';
import { BinaryPrpcClient } from '@/generic_libs/tools/prpc_client';

import {
  PrpcQueryBaseOptions,
  PrpcMethod,
  genPrpcQueryKey,
  PrpcServiceMethodKeys,
  PrpcMethodResponse,
  PrpcMethodRequest,
} from './common';

export interface UsePrpcQueriesOptions<S, MK, Req, Res, TError, TData>
  extends Omit<PrpcQueryBaseOptions<S, MK, Req>, 'request'> {
  readonly requests: readonly Req[];
  readonly options?: Omit<
    UseQueryOptions<Res, TError, TData, readonly unknown[]>,
    'queryKey' | 'queryFn' | 'context'
  >;
  readonly context?: UseQueryOptions['context'];
}

/**
 * Call a pRPC method via `@tanstack/react-query`.
 *
 * This hook
 *  * reduces boilerplate, and
 *  * ensures the `queryKey` is populated correctly.
 */
export function usePrpcQueries<
  Service extends object,
  MK extends PrpcServiceMethodKeys<Service>,
  TError = unknown,
  TData = PrpcMethodResponse<Service[MK]>,
>(
  opts: UsePrpcQueriesOptions<
    Service,
    MK,
    PrpcMethodRequest<Service[MK]>,
    PrpcMethodResponse<Service[MK]>,
    TError,
    TData
  >,
) {
  const { requests, options, context, ...baseOpts } = opts;
  const { host, insecure, ClientImpl, method } = baseOpts;

  const { identity } = useAuthState();
  const getAccessToken = useGetAccessToken();
  const client = new ClientImpl(
    new BinaryPrpcClient({ host, insecure, getAccessToken }),
  );
  const m =
    // `method` is constrained to be a key that has an associated property of
    // type `PrpcMethod` in a `Service`. Therefore `client[method]` is
    // guaranteed to be a `PrpcMethod`. TSC isn't smart enough to know that,
    // so we need to use type casting.
    (
      client[method] as PrpcMethod<
        PrpcMethodRequest<Service[MK]>,
        PrpcMethodResponse<Service[MK]>
      >
    ).bind(client);

  type Query = Omit<
    UseQueryOptions<
      PrpcMethodResponse<Service[MK]>,
      TError,
      TData,
      ReadonlyArray<unknown>
    >,
    'context'
  >;

  return useQueries({
    queries: requests.map<Query>((request) => ({
      queryKey: genPrpcQueryKey(identity, {
        ...baseOpts,
        request,
      }),
      queryFn: async () => {
        return await m(request);
      },
      ...options,
    })),
    context,
  });
}
