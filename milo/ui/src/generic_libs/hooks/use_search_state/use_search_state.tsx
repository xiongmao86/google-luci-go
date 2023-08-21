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

import {
  Dispatch,
  ReactNode,
  SetStateAction,
  createContext,
  useCallback,
  useContext,
  useMemo,
} from 'react';
import { useLatest } from 'react-use';

import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';

export interface CreateSearchStateHookOptions<S> {
  readonly keys: readonly string[];
  readonly fromKV: (params: Record<string, string | null>) => S;
  readonly toKV: (state: S) => Record<string, string | null>;
}

export interface SearchStateProviderProps {
  readonly children: ReactNode;
}

/**
 * Create a `useSearchState` hook. The state is persisted to and recovered from
 * the URL search param according to the `parseState` and `serializeState`
 * function.
 */
// Define those params in the hook creation phase so they cannot be changed
// during rendering phase. This makes the implementation much  simpler as we do
// not need to handle updates to them.
export function createSearchStateContext<S>({
  keys,
  fromKV,
  toKV,
}: CreateSearchStateHookOptions<S>) {
  const StateCtx = createContext<
    readonly [S, Dispatch<SetStateAction<S>>] | null
  >(null);

  const GetURLCtx = createContext<((state: S) => string) | null>(null);

  function SearchStateProvider({ children }: SearchStateProviderProps) {
    const [searchParams, setSearchParams] = useSyncedSearchParams();
    const values = keys.map((k) => searchParams.get(k));
    const state = useMemo(
      () => fromKV(Object.fromEntries(keys.map((k, i) => [k, values[i]]))),
      // The state is calculated from those values (note that `keys` are
      // stable). Use `values` as dependency list to ensure `state` is
      // referentially stable when `values`'s content is not update.
      // eslint-disable-next-line react-hooks/exhaustive-deps
      values
    );

    const depsRef = useLatest({ state, setSearchParams });
    const setState = useCallback(
      (action: SetStateAction<S>) => {
        const { state, setSearchParams } = depsRef.current;
        const newState =
          typeof action === 'function'
            ? // The type casting here is invalid when `S` is a function. This
              // is OK as the same limitation is also present in the state
              // setter from `useState()`.
              (action as (prevState: S) => S)(state)
            : action;
        setSearchParams((prev) => {
          const next = new URLSearchParams(prev);
          for (const [k, v] of Object.keys(toKV(newState))) {
            if (v === null) {
              next.delete(k);
            } else {
              next.set(k, v);
            }
          }
          return next;
        });
        // This ensures calling the dispatch multiple times will not cause the
        // result from the previous actions to be ignored when `action` is an
        // updater.
        depsRef.current.state = newState;
      },
      [depsRef]
    );

    const ctxValue = useMemo(
      () => [state, setState] as const,
      [state, setState]
    );

    const otherParams = new URLSearchParams(searchParams);
    for (const key of keys) {
      otherParams.delete(key);
    }
    const otherParamsStr = otherParams.toString();
    const getURLForState = useCallback(
      (newState: S) => {
        const stateParams = new URLSearchParams(
          Object.entries(toKV(newState)).filter(
            ([_, v]) => v !== null
          ) as Array<[string, string]>
        );
        const stateParamsStr = stateParams.toString();
        const divider = otherParamsStr && stateParamsStr ? '&' : '';
        const prefix = otherParamsStr || stateParamsStr ? '?' : '';
        return prefix + otherParamsStr + divider + stateParamsStr;
      },
      [otherParamsStr]
    );
    return (
      <StateCtx.Provider value={ctxValue}>
        <GetURLCtx.Provider value={getURLForState}>
          {children}
        </GetURLCtx.Provider>
      </StateCtx.Provider>
    );
  }

  /**
   * A hook similar to `useState` except that
   * 1. the state is persisted to the URL search param, and
   * 2. initial state cannot be specified (it's parsed from the initial URL
   *    search param), and
   * 3. it can only be used within a co-created `<SearchStateProvider />`.
   *
   * Note that calling the state setter from `useSearchState` with an updater
   * function will execute the updater function immediately, while calling the
   * state setter from `useState` with an updater function may delay the
   * execution of the updater function (on the 2nd call onwards). This should
   * not matter if the updater function is pure (as it should be).
   */
  function useSearchState() {
    const ctx = useContext(StateCtx);
    if (!ctx) {
      throw new Error(
        'useSearchState must be used within a co-created SearchStateProvider'
      );
    }
    return ctx;
  }

  function useGetSearchStateURL() {
    const getSearchStateURL = useContext(GetURLCtx);
    if (!getSearchStateURL) {
      throw new Error(
        'useGetSearchStateURL must be used within a co-created SearchStateProvider'
      );
    }
    return getSearchStateURL;
  }

  return {
    SearchStateProvider,
    useSearchState,
    useGetSearchStateURL,
  };
}
