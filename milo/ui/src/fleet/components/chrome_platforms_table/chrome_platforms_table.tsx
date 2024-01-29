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

import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
} from '@mui/material';

import { ChromePlatform } from '@/proto/infra/unifiedfleet/api/v1/models/chrome_platform.pb';

import { ChromePlatformRow } from './chrome_platform_row';

interface ChromePlatformsTableProps {
  platforms: readonly ChromePlatform[];
}

// An TreeStatusTable shows the most recent tree status updates.
export function ChromePlatformsTable({ platforms }: ChromePlatformsTableProps) {
  if (!platforms.length) {
    return null;
  }

  const fit = { width: '1px', whiteSpace: 'nowrap' };
  return (
    <Table size="small">
      <TableHead>
        <TableRow>
          <TableCell>Description</TableCell>
          <TableCell sx={fit}>Manufacturer</TableCell>
          <TableCell sx={fit}>Updated</TableCell>
        </TableRow>
      </TableHead>
      <TableBody>
        {platforms.map((platform) => {
          return <ChromePlatformRow key={platform.name} platform={platform} />;
        })}
      </TableBody>
    </Table>
  );
}
