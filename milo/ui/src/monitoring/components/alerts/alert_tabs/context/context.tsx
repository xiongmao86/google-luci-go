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

import { createContext, ReactNode, useEffect, useState } from 'react';

import { ExtendedAlert } from '@/monitoring/pages/monitoring_page/context';

interface SelectedAlertsContext {
  readonly selectedAlerts?: ExtendedAlert[] | undefined;
  readonly updateSelectedAlerts: (alerts: ExtendedAlert[] | undefined) => void;
  readonly addAlertToSelectedAlerts: (alert: ExtendedAlert) => void;
  readonly removeAlertFromSelectedAlerts: (alert: ExtendedAlert) => void;
}

export const SelectedAlertsCtx = createContext<
  SelectedAlertsContext | undefined
>(undefined);

interface SelectedAlertsProviderProps {
  alerts: ExtendedAlert[];
  children: ReactNode;
}

export function SelectedAlertsProvider({
  alerts,
  children,
}: SelectedAlertsProviderProps) {
  const [selectedAlerts, setSelectedAlerts] = useState<
    ExtendedAlert[] | undefined
  >(undefined);

  useEffect(() => {
    // If alerts were update we need to remove any selected
    // alerts which are no longer in the alerts list.
    if (alerts && selectedAlerts) {
      if (
        selectedAlerts.some(
          (a) => alerts.findIndex((a2) => a2.key === a.key) < 0,
        )
      ) {
        setSelectedAlerts(
          alerts.filter((a) =>
            selectedAlerts.findIndex((a2) => a2.key === a.key),
          ),
        );
      }
    }
  }, [alerts, selectedAlerts]);

  function updateSelectedAlerts(alerts: ExtendedAlert[] | undefined) {
    setSelectedAlerts(alerts);
  }

  function addAlertToSelectedAlerts(alert: ExtendedAlert) {
    setSelectedAlerts([...(selectedAlerts || []), alert]);
  }

  function removeAlertFromSelectedAlerts(alert: ExtendedAlert) {
    setSelectedAlerts(selectedAlerts?.filter((a) => a.key !== alert.key) || []);
  }

  return (
    <SelectedAlertsCtx.Provider
      value={{
        selectedAlerts,
        updateSelectedAlerts,
        addAlertToSelectedAlerts,
        removeAlertFromSelectedAlerts,
      }}
    >
      {children}
    </SelectedAlertsCtx.Provider>
  );
}
