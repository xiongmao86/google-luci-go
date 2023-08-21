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

import { useCallback, useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useLatest } from 'react-use';

export function createSearchStateHook<S>(
  parseState: (params: URLSearchParams) => S,
  serializeState: (state: S) => URLSearchParams
) {
  return function useSearchState() {
    const [searchParams, setSearchParams] = useSearchParams();
    const state = useMemo(() => parseState(searchParams), [searchParams]);

    const depsRef = useLatest({ state, setSearchParams });
    const setState = useCallback(
      (nextState: S) => {
        const { setSearchParams } = depsRef.current;
        setSearchParams(serializeState(nextState));
        // This ensures calling the dispatch multiple times will not cause the
        // result from the previous actions to be ignored.
        depsRef.current.state = nextState;
      },
      [depsRef]
    );
    return [state, setState] as const;
  };
}
