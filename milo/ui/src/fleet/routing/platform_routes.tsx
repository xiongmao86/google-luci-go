// Copyright 2025 The LUCI Authors.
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

import { lazy, ReactElement } from 'react';
import { Navigate, RouteObject } from 'react-router';

import { Platform } from '@/proto/go.chromium.org/infra/fleetconsole/api/fleetconsolerpc/service.pb';

import { PlatformDependentPage } from './platform_dependent_page';

export type PageConfig = Partial<
  Record<Platform, React.ComponentType | ReactElement>
>;

const routeManifest: Record<string, PageConfig> = {
  '': {
    [Platform.ANDROID]: <Navigate to={'repairs'} />,
    [Platform.CHROMEOS]: <Navigate to={'devices'} />,
  },

  repairs: {
    [Platform.ANDROID]: lazy(() => import('@/fleet/pages/android/repairs')),
  },

  devices: {
    [Platform.ANDROID]: lazy(
      () => import('@/fleet/pages/device_list_page/android'),
    ),
    [Platform.CHROMEOS]: lazy(
      () => import('@/fleet/pages/device_list_page/chromeos'),
    ),
  },

  'admin-tasks': {
    [Platform.CHROMEOS]: lazy(() => import('@/fleet/pages/admin_tasks_page')),
  },
};

export const generateRoutes = (): RouteObject[] => {
  return Object.entries(routeManifest).map(
    ([path, pageConfig]): RouteObject => {
      return {
        path: path,
        element: <PlatformDependentPage pageConfig={pageConfig} />,
      };
    },
  );
};
