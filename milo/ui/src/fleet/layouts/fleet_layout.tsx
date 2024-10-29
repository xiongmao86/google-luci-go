import { styled } from '@mui/material';
import { Outlet } from 'react-router-dom';
import { useLocalStorage } from 'react-use';

import { CookieConsentBar } from '@/common/layouts/cookie_consent_bar';
import { PrivacyFooter } from '@/common/layouts/privacy_footer';
import { Sidebar } from '@/common/layouts/side_bar';
import {
  QueuedStickyScrollingBase,
  StickyOffset,
  Sticky,
} from '@/generic_libs/components/queued_sticky';

import { FleetBar } from './fleet_bar';

const ScrollingBase = styled(QueuedStickyScrollingBase)`
  display: grid;
  min-height: 100vh;
  grid-template-rows: auto 1fr auto;
  grid-template-columns: auto 1fr;
  grid-template-areas:
    'app-bar app-bar'
    'sidebar main'
    'sidebar footer';
`;

export const SIDE_BAR_OPEN_CACHE_KEY = 'side-bar-open';

export const FleetLayout = () => {
  const [sidebarOpen = true, setSidebarOpen] = useLocalStorage<boolean>(
    SIDE_BAR_OPEN_CACHE_KEY,
  );

  return (
    <ScrollingBase>
      <Sticky
        top
        sx={{ gridArea: 'app-bar', zIndex: (theme) => theme.zIndex.appBar }}
      >
        <FleetBar open={sidebarOpen} handleSidebarChanged={setSidebarOpen} />
      </Sticky>
      <Sticky
        left
        sx={{ gridArea: 'sidebar', zIndex: (theme) => theme.zIndex.drawer }}
      >
        <Sidebar open={sidebarOpen} />
      </Sticky>
      <Sticky top sx={{ gridArea: 'footer' }}>
        <PrivacyFooter />
      </Sticky>
      <StickyOffset component="main" sx={{ gridArea: 'main' }}>
        {/* Do not conditionally render the <Outlet /> base on the navigation
         ** state. Otherwise the page state will be reset if a page navigates
         ** to itself, which can happen when the query search param is updated.
         ** In the worst case, this may lead to infinite reload if the query
         ** search param is updated when the component is mounted. */}
        <Outlet />
      </StickyOffset>
      <CookieConsentBar />
    </ScrollingBase>
  );
};
