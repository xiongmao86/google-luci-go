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

import '../components/groups.css';

import Paper from '@mui/material/Paper';
import { Helmet } from 'react-helmet';

import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { useDeclarePageId } from '@/common/components/page_meta';
import { UiPage } from '@/common/constants/view';
import { TrackLeafRoutePageView } from '@/generic_libs/components/google_analytics';

export function LookupPage() {
  return (
    <Paper className="lookup-container-paper">
      <span>Lookup Page</span>
    </Paper>
  );
}

export function Component() {
  useDeclarePageId(UiPage.AuthLookup);

  return (
    <TrackLeafRoutePageView contentGroup="authdb-lookup">
      <Helmet>
        <title>Lookup</title>
      </Helmet>
      <RecoverableErrorBoundary
        // See the documentation in `<LoginPage />` to learn why we handle error
        // this way.
        key="authdb-group"
      >
        <LookupPage />
      </RecoverableErrorBoundary>
    </TrackLeafRoutePageView>
  );
}
