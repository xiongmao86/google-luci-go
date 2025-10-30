import { isValidElement } from 'react';

import { Platform } from '@/proto/go.chromium.org/infra/fleetconsole/api/fleetconsolerpc/service.pb';

import { PlatformNotAvailable } from '../components/platform_not_available';
import { usePlatform } from '../hooks/usePlatform';
import { PageNotFoundPage } from '../pages/not_found_page';

import { PageConfig } from './platform_routes';

interface PlatformDependentPageProps {
  pageConfig: PageConfig;
}

export const PlatformDependentPage = ({
  pageConfig,
}: PlatformDependentPageProps) => {
  const { platform } = usePlatform();

  const Component = pageConfig[platform];

  if (Component) {
    if (isValidElement(Component)) {
      return Component;
    }

    return <Component />;
  }

  const availablePlatforms = Object.keys(pageConfig).map(
    (p) => Number(p) as Platform,
  );
  if (availablePlatforms.length > 0) {
    return <PlatformNotAvailable availablePlatforms={availablePlatforms} />;
  }

  return <PageNotFoundPage />;
};
