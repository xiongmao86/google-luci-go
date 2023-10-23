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

import { Build } from '@/proto/go.chromium.org/luci/buildbucket/proto/build.pb';
import { Status } from '@/proto/go.chromium.org/luci/buildbucket/proto/common.pb';

export type DefinedStatus = Exclude<
  Status,
  Status.UNSPECIFIED | Status.ENDED_MASK
>;

export type OutputBuild = DeepNonNullableProps<
  Build & { status: DefinedStatus },
  'builder' | 'createTime'
>;

export const BUILD_STATUS_DISPLAY_MAP = Object.freeze({
  [Status.SCHEDULED]: 'scheduled',
  [Status.STARTED]: 'running',
  [Status.SUCCESS]: 'succeeded',
  [Status.FAILURE]: 'failed',
  [Status.INFRA_FAILURE]: 'infra failed',
  [Status.CANCELED]: 'canceled',
});

export const BUILD_STATUS_CLASS_MAP = Object.freeze({
  [Status.SCHEDULED]: 'scheduled',
  [Status.STARTED]: 'started',
  [Status.SUCCESS]: 'success',
  [Status.FAILURE]: 'failure',
  [Status.INFRA_FAILURE]: 'infra-failure',
  [Status.CANCELED]: 'canceled',
});

export const BUILD_STATUS_ICON_MAP = Object.freeze({
  [Status.SCHEDULED]: 'schedule',
  [Status.STARTED]: 'pending',
  [Status.SUCCESS]: 'check_circle',
  [Status.FAILURE]: 'error',
  [Status.INFRA_FAILURE]: 'report',
  [Status.CANCELED]: 'cancel',
});

export const BUILD_STATUS_COLOR_MAP = Object.freeze({
  [Status.SCHEDULED]: 'var(--scheduled-color)',
  [Status.STARTED]: 'var(--started-color)',
  [Status.SUCCESS]: 'var(--success-color)',
  [Status.FAILURE]: 'var(--failure-color)',
  [Status.INFRA_FAILURE]: 'var(--critical-failure-color)',
  [Status.CANCELED]: 'var(--canceled-color)',
});

export const BUILD_STATUS_COLOR_THEME_MAP = Object.freeze({
  [Status.SCHEDULED]: 'scheduled',
  [Status.STARTED]: 'started',
  [Status.SUCCESS]: 'success',
  [Status.FAILURE]: 'error',
  [Status.INFRA_FAILURE]: 'criticalFailure',
  [Status.CANCELED]: 'canceled',
});
