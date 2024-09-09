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

import { useContext } from 'react';

import { SelectedAlertsCtx } from './context';

export function useSelectedAlerts() {
  const context = useContext(SelectedAlertsCtx);
  if (!context) {
    throw new Error(
      'useSelectedAlerts can only be used in a SelectedAlertsProvider',
    );
  }

  return context.selectedAlerts;
}

export function useUpdateSelectedAlerts() {
  const context = useContext(SelectedAlertsCtx);
  if (!context) {
    throw new Error(
      'useUpdateSelectedAlerts can only be used in a SelectedAlertsProvider',
    );
  }

  return context.updateSelectedAlerts;
}

export function useAddAlertToSelectedAlerts() {
  const context = useContext(SelectedAlertsCtx);
  if (!context) {
    throw new Error(
      'useAddAlertToSelectedAlerts can only be used in a SelectedAlertsProvider',
    );
  }

  return context.addAlertToSelectedAlerts;
}

export function useRemoveAlertFromSelectedAlerts() {
  const context = useContext(SelectedAlertsCtx);
  if (!context) {
    throw new Error(
      'useRemoveAlertFromSelectedAlerts can only be used in a SelectedAlertsProvider',
    );
  }

  return context.removeAlertFromSelectedAlerts;
}
