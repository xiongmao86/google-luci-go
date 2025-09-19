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

import { RouteObject } from 'react-router';

import { invocationPageRedirectLoader } from '@/test_investigation/loaders/invocation_page_redirect_loader';
import { legacyTestInvestigateLoader } from '@/test_investigation/loaders/legacy_redirect_loader';

export const testInvestigationRoutes: RouteObject[] = [
  // This route catches the OLD test page URL
  {
    path: 'invocations/:invocationId/tests/:testId/variants/:variantHash',
    loader: legacyTestInvestigateLoader,
    element: null,
  },

  // This route catches the OLD invocation page URL (plural) and redirects
  {
    path: 'invocations/:invocationId',
    loader: invocationPageRedirectLoader,
    element: null,
  },

  // This is the NEW invocation page URL (singular)
  {
    path: 'invocation/:invocationId',
    lazy: () => import('@/test_investigation/pages/invocation_page'),
  },

  // These are the NEW test details page routes
  {
    path: 'invocation/:invocationId/module/:module/scheme/:scheme/variant/:variant/coarse/:coarse/fine/:fine/case/:case',
    lazy: () => import('@/test_investigation/pages/test_investigate_page'),
  },
  {
    path: 'invocation/:invocationId/module/:module/scheme/:scheme/variant/:variant/coarse/:coarse/case/:case',
    lazy: () => import('@/test_investigation/pages/test_investigate_page'),
  },
  {
    path: 'invocation/:invocationId/module/:module/scheme/:scheme/variant/:variant/fine/:fine/case/:case',
    lazy: () => import('@/test_investigation/pages/test_investigate_page'),
  },
  {
    path: 'invocation/:invocationId/module/:module/scheme/:scheme/variant/:variant/case/:case',
    lazy: () => import('@/test_investigation/pages/test_investigate_page'),
  },
];
