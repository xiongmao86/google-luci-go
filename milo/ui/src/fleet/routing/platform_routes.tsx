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
