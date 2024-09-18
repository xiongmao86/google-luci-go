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

import { createContext, ReactNode, useState } from 'react';

interface AlertTableContext {
  expanded: string[];
  updateExpanded: (expanded: string[]) => void;
  addAlertToExpanded: (key: string) => void;
  removeAlertFromExpanded: (key: string) => void;
}

export const AlertTableCtx = createContext<AlertTableContext | null>(null);

interface AlerTableProviderProps {
  children: ReactNode;
}

export function AlertsTableProvider({ children }: AlerTableProviderProps) {
  const [expanded, setExpanded] = useState<string[]>([]);
  function updateExpanded(expanded: string[]) {
    setExpanded(expanded);
  }

  function addAlertToExpanded(key: string) {
    setExpanded([...expanded, key]);
  }

  function removeAlertFromExpanded(key: string) {
    setExpanded(expanded.filter((a) => a !== key));
  }
  return (
    <AlertTableCtx.Provider
      value={{
        expanded,
        updateExpanded,
        addAlertToExpanded,
        removeAlertFromExpanded,
      }}
    >
      {children}
    </AlertTableCtx.Provider>
  );
}
