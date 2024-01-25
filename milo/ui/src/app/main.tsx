// Copyright 2020 The LUCI Authors.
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

import { Settings } from 'luxon';
import { configure } from 'mobx';
import { createRoot } from 'react-dom/client';
import { Workbox } from 'workbox-window';

import '@/common/api/stackdriver_errors';
import { initDefaultTrustedTypesPolicy } from '@/common/tools/sanitize_html';
import {
  assertNonNullable,
  createStaticTrustedURL,
} from '@/generic_libs/tools/utils';
import '@/proto_utils/duration_patch';

import { App } from './App';

/**
 * Whether the UI service worker should be enabled.
 */
declare const ENABLE_UI_SW: boolean;

if (navigator.serviceWorker && ENABLE_UI_SW) {
  // vite-plugin-pwa hosts the service worker in a different route in dev
  // mode.
  // See https://vite-pwa-org.netlify.app/guide/development.html#injectmanifest-strategy
  const uiSwUrl = import.meta.env.DEV ? '/ui/dev-sw.js?dev-sw' : '/ui/ui_sw.js';
  const workbox = new Workbox(
    createStaticTrustedURL('ui-sw-js-static', uiSwUrl),
    { type: import.meta.env.DEV ? 'module' : 'classic' },
  );

  workbox.register().then((r) => {
    // When the service worker is being updated, load all the lazy loaded
    // modules. This prevents errors when navigating to a view that requires an
    // outdated and purged JS module.
    //
    // It's possible that the service worker clears the caches before all
    // modules are loaded. This is not a big issue since:
    // 1. Users may not navigate to the page that requires the module.
    // 2. The error can be fixed by refreshing the page.
    // 3. This should be rare since all modules should be served from the cache.
    // 4. If this happens frequently, we can add a small delay before activating
    //    the service worker.
    function preloadLazyRoutes() {
      preloadModules();
      r?.removeEventListener('updatefound', preloadLazyRoutes);
    }
    r?.addEventListener('updatefound', preloadLazyRoutes);
  });
}

initDefaultTrustedTypesPolicy();

// TODO(crbug/1347294): encloses all state modifying actions in mobx actions
// then delete this.
configure({ enforceActions: 'never' });

const container = assertNonNullable(document.getElementById('app-root'));
const root = createRoot(container);
root.render(<App initOpts={{ isDevEnv: import.meta.env.DEV }} />);

Settings.throwOnInvalid = true;
declare module 'luxon' {
  interface TSSettings {
    throwOnInvalid: true;
  }
}
