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
import Link from '@mui/material/Link';

import { CopyToClipboard } from '@/generic_libs/components/copy_to_clipboard';

interface TestInfoBreadcrumbsProps {
  invocation: string;
  module: string;
  suite: string;
}

export function TestInfoBreadcrumbs({
  invocation,
  module,
  suite,
}: TestInfoBreadcrumbsProps) {
  return (
    <Breadcrumbs
      aria-label="breadcrumb"
      separator={<NavigateNextIcon fontSize="small"></NavigateNextIcon>}
    >
      <Typography variant="caption">
        Invocation:
        {invocation && (
          <Link
            target="_blank"
            href={`/ui/test-investigate/invocations/${invocation}/`}
          >
            {invocation}
          </Link>
        )}
        <CopyToClipboard
          textToCopy={invocation}
          aria-label="Copy invocation."
          sx={{ ml: 0.5 }}
        />
      </Typography>

      <Typography variant="caption">
        Module: {module}
        <CopyToClipboard
          textToCopy={module}
          aria-label="Copy module name."
          sx={{ ml: 0.5 }}
        />
      </Typography>
      <Typography variant="caption">
        Suite: {suite}
        <CopyToClipboard
          textToCopy={suite}
          aria-label="Copy suite name."
          sx={{ ml: 0.5 }}
        />
      </Typography>
    </Breadcrumbs>
  );
}
