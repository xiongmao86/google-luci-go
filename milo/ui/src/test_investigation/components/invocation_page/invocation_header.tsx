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

import { Chip } from '@mui/material';
import { DateTime } from 'luxon';

import {
  PageSummaryLine,
  SummaryLineItem,
} from '@/common/components/page_summary_line';
import { PageTitle } from '@/common/components/page_title';
import { Timestamp } from '@/common/components/timestamp';
import {
  getStatusStyle,
  INVOCATION_STATE_TO_SEMANTIC_STATUS,
} from '@/common/styles/status_styles';
import {
  Invocation,
  Invocation_State,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/invocation.pb';

interface InvocationHeaderProps {
  invocation: Invocation;
}

export function InvocationHeader({ invocation }: InvocationHeaderProps) {
  const displayInvocationId = invocation.name.startsWith('invocations/')
    ? invocation.name.substring('invocations/'.length)
    : invocation.name;
  const invocationStateStyle = getStatusStyle(
    INVOCATION_STATE_TO_SEMANTIC_STATUS[invocation.state] || 'unknown',
  );
  const InvStateIcon = invocationStateStyle.icon;

  return (
    <>
      <PageTitle viewName="Invocation" resourceName={displayInvocationId} />
      <PageSummaryLine>
        <SummaryLineItem label="State">
          <Chip
            icon={
              InvStateIcon ? (
                <InvStateIcon sx={{ color: invocationStateStyle.iconColor }} />
              ) : undefined
            }
            label={Invocation_State[invocation.state] || 'Unknown'}
            size="small"
            sx={{
              backgroundColor: invocationStateStyle.backgroundColor,
              color: invocationStateStyle.onBackgroundColor,
            }}
          />
        </SummaryLineItem>
        <SummaryLineItem label="Created by">
          {invocation.createdBy || 'N/A'}
        </SummaryLineItem>
        <SummaryLineItem label="Created">
          <Timestamp datetime={DateTime.fromISO(invocation.createTime || '')} />
        </SummaryLineItem>
        <SummaryLineItem label="Finalized">
          <Timestamp
            datetime={DateTime.fromISO(invocation.finalizeTime || '')}
          />
        </SummaryLineItem>
      </PageSummaryLine>
    </>
  );
}
