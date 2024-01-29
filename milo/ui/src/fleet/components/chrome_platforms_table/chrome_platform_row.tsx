// Copyright 2024 The LUCI Authors.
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

import { TableCell, TableRow } from '@mui/material';
import { DateTime } from 'luxon';

import { Timestamp } from '@/common/components/timestamp';
import { ChromePlatform } from '@/proto/infra/unifiedfleet/api/v1/models/chrome_platform.pb';

interface ChromePlatformRowProps {
  platform: ChromePlatform;
}

// An row in the TreeStatusTable containing a single status update.
export function ChromePlatformRow({ platform }: ChromePlatformRowProps) {
  const updateTime = platform.updateTime
    ? DateTime.fromISO(platform.updateTime)
    : undefined;

  const fit = { width: '1px', whiteSpace: 'nowrap' };
  return (
    <TableRow hover>
      <TableCell>{platform.description}</TableCell>
      <TableCell sx={fit}>{platform.manufacturer}</TableCell>
      <TableCell sx={fit}>
        <Timestamp datetime={updateTime} />
      </TableCell>
    </TableRow>
  );
}
