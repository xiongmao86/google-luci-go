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

import { builderPath } from '@/monitoringv2/util/server_json';

import { StructuredAlert } from '../alerts/alert_tabs';

const builderID = {
  project: 'chromium',
  bucket: 'ci',
  builder: 'linux-rel',
};
export const testAlert: StructuredAlert = {
  alert: {
    kind: 'builder',
    key: builderPath(builderID),
    builderID: builderID,
    consecutiveFailures: 2,
    consecutivePasses: 0,
    history: [],
  },
  children: [],
  consecutiveFailures: 2,
  consecutivePasses: 0,
};

export const testAlert2: StructuredAlert = {
  alert: {
    kind: 'step',
    key: `${builderPath(builderID)}/compile`,
    builderID: builderID,
    stepName: 'compile',
    consecutiveFailures: 2,
    consecutivePasses: 0,
    history: [],
  },
  consecutiveFailures: 2,
  consecutivePasses: 0,
  children: [],
};
