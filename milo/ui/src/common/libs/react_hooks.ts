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

/* eslint-disable react-hooks/rules-of-hooks */

import { GrpcError } from '@chopsui/prpc-client';
import {
  UseQueryOptions,
  UseQueryResult,
  useQuery,
} from '@tanstack/react-query';

import {
  useAuthState,
  useGetAccessToken,
} from '@/common/components/auth_state_provider';

import { CacheOption } from './cached_fn';
import { PrpcClientExt } from './prpc_client_ext';

// Because when the type is extended,
export type PrpcMethod<Req, Ret> = (
  req: Req,
  opt?: CacheOption
) => Promise<Ret>;

export type PrpcServiceMethodKeys<S> = keyof {
  // The request type has to be `any` because the argument type must be contra-
  // variant when sub-typing a function.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  [MK in keyof S as Required<S>[MK] extends PrpcMethod<any, object>
    ? MK
    : never]: S[MK];
};

export type PrpcMethodRequest<T> = T extends (
  req: infer R,
  opt?: CacheOption
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
) => Promise<any>
  ? R
  : never;

export type PrpcMethodResponse<T> = T extends (
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  req: any,
  opt?: CacheOption
) => Promise<infer R>
  ? R
  : never;

export interface UsePrpcQueryOptions<S, MK, Req, Res, TError, TData> {
  readonly host: string;
  readonly insecure?: boolean;
  readonly Service: Constructor<S, [PrpcClientExt]> & { SERVICE: string };
  readonly method: MK;
  readonly request: Req;

  /**
   * options will be passed to `useQuery` from `@tanstack/react-query`.
   */
  readonly options?: Omit<
    UseQueryOptions<Res, TError, TData, [string, string, string, MK, Req]>,
    'queryKey' | 'queryFn'
  >;
}

export function usePrpcQuery<
  S extends object,
  MK extends PrpcServiceMethodKeys<S>,
  M extends Required<S>[MK],
  Req extends PrpcMethodRequest<M>,
  Res extends PrpcMethodResponse<M>,
  TError = GrpcError,
  TData = Res
>(
  opts: UsePrpcQueryOptions<S, MK, Req, Res, TError, TData>
): UseQueryResult<TData, TError> {
  const { host, insecure, Service, method, request, options } = opts;

  const { identity } = useAuthState();
  const getAccessToken = useGetAccessToken();
  return useQuery({
    queryKey: [identity, host, Service.SERVICE, method, request],
    queryFn: async () => {
      const service = new Service(
        new PrpcClientExt({ host, insecure }, getAccessToken)
      );
      // `method` is constrained to be a key that has an associated property of
      // type `PrpcMethod` in a `Service`.
      // Therefore `service[method]` is guaranteed to be a `PrpcMethod`.
      // TSC isn't smart enough to know that, so we need to use type casting.
      return await (service[method] as PrpcMethod<Req, Res>)(
        request,
        // Let react-query handle caching.
        {
          acceptCache: false,
          skipUpdate: true,
        }
      );
    },
    ...options,
  });
}
