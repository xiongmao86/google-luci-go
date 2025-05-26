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

import NavigateNextIcon from '@mui/icons-material/NavigateNext';
import { Breadcrumbs, Typography } from '@mui/material';

import { CopyToClipboard } from '@/generic_libs/components/copy_to_clipboard';
import { Invocation } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/invocation.pb';

interface TestInfoBreadcrumbsProps {
  invocation: Invocation;
  testSuiteName: string;
}

export function TestInfoBreadcrumbs({
  invocation,
  testSuiteName,
}: TestInfoBreadcrumbsProps) {
  return (
    <Breadcrumbs
      aria-label="breadcrumb"
      separator={<NavigateNextIcon fontSize="small"></NavigateNextIcon>}
    >
      <Typography variant="caption">
        Invocation: {invocation.name}
        <CopyToClipboard
          textToCopy={invocation.name}
          aria-label="Copy test ID."
          sx={{ ml: 0.5 }}
        />
      </Typography>
      <Typography variant="caption">
        Module:
        <CopyToClipboard
          textToCopy={invocation.name}
          aria-label="Copy test ID."
          sx={{ ml: 0.5 }}
        />
      </Typography>
      <Typography variant="caption">
        Suite: {testSuiteName}:
        <CopyToClipboard
          textToCopy={invocation.name}
          aria-label="Copy test ID."
          sx={{ ml: 0.5 }}
        />
      </Typography>
    </Breadcrumbs>
  );
}
