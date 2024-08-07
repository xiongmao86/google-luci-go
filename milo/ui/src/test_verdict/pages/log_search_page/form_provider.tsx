// Copyright 2024 The LUCI Authors.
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

import { DateTime } from 'luxon';
import { ReactNode, createContext } from 'react';

/**
 * FormData represent fields directly managed by the <LogSearch />.
 */
export interface FormData {
  testIDStr: string;
  isTestIDStrPrefix: boolean;
  artifactIDStr: string;
  isArtifactIDStrPrefix: boolean;
  searchStr: string;
  isSearchStrRegex: boolean;
}

/**
 * CompleteFormToSearch represent all fields that can be used for searching artifacts.
 * startTime and endTime are not directly managed by <LogSearch />,
 * but they are needed for the log search query.
 */
export interface CompleteFormToSearch extends FormData {
  startTime: DateTime | null;
  endTime: DateTime | null;
}

// Use `null` to denote missing context provider.
// `undefined` means there's no form to search.
export const FormCtx = createContext<CompleteFormToSearch | undefined | null>(
  null,
);

export interface FormContextProviderProps {
  readonly form?: CompleteFormToSearch;
  readonly children: ReactNode;
}

export function FormContextProvider({
  form,
  children,
}: FormContextProviderProps) {
  return <FormCtx.Provider value={form}>{children}</FormCtx.Provider>;
}
