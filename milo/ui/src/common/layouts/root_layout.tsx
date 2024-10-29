import { ReactNode } from 'react';
import { UIMatch, useMatches } from 'react-router-dom';

import { AuthStateInitializer } from '@/common/components/auth_state_provider';
import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { BaseLayout } from '@/common/layouts/base_layout';
import { SyncedSearchParamsProvider } from '@/generic_libs/hooks/synced_search_params';

import { PermCheckProvider } from '../components/perm_check_provider';

export function RootLayout() {
  const matches = useMatches() as UIMatch<
    unknown,
    { layout?: () => ReactNode }
  >[];

  // [.at(-1)] If a custom layot is defined by multiple sub routes we want to
  // use the deepest node
  const Layout = matches.filter((x) => x.handle?.layout).at(-1)?.handle?.layout;

  return (
    <SyncedSearchParamsProvider>
      <AuthStateInitializer>
        <PermCheckProvider>
          <RecoverableErrorBoundary>
            {Layout ? <Layout /> : <BaseLayout />}
          </RecoverableErrorBoundary>
        </PermCheckProvider>
      </AuthStateInitializer>
    </SyncedSearchParamsProvider>
  );
}
