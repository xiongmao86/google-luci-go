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

import BugReportIcon from '@mui/icons-material/BugReport';
import KeyboardArrowDownIcon from '@mui/icons-material/KeyboardArrowDown';
import SourceIcon from '@mui/icons-material/Source';
import { Box, Button, Menu, MenuItem } from '@mui/material';
import { useMemo, useRef, useState } from 'react';

import { useInvocation, useTestVariant } from '@/test_investigation/context';

import {
  constructFileBugUrl,
  constructCodesearchUrl,
  getVariantValue,
} from '../../../utils/test_info_utils';

const compareLink = '#compare-todo';

export function OverviewActionsSection() {
  const [openRerunMenu, setOpenRerunMenu] = useState(false);
  const [openComparisonMenu, setOpenComparisonMenu] = useState(false);

  const rerunRef = useRef<HTMLButtonElement>(null);
  const comparisonRef = useRef<HTMLButtonElement>(null);

  const testVariant = useTestVariant();
  const invocation = useInvocation();
  const builder = getVariantValue(testVariant.variant, 'builder');

  const fileBugUrl = useMemo(
    () =>
      constructFileBugUrl(
        invocation,
        testVariant,
        builder,
        '[HOTLIST_ID_PLACEHOLDER]',
      ),
    [invocation, testVariant, builder],
  );

  const codesearchUrl = useMemo(
    () => constructCodesearchUrl(testVariant.testMetadata?.location),
    [testVariant.testMetadata?.location],
  );

  const closeComparisonMenu = (event: Event | React.SyntheticEvent) => {
    if (
      comparisonRef.current &&
      comparisonRef.current.contains(event.target as HTMLElement)
    ) {
      return;
    }

    setOpenComparisonMenu(false);
  };

  const closeRerunMenu = (event: Event | React.SyntheticEvent) => {
    if (
      rerunRef.current &&
      rerunRef.current.contains(event.target as HTMLElement)
    ) {
      return;
    }

    setOpenRerunMenu(false);
  };

  return (
    <Box
      sx={{
        mt: 'auto',
        pt: 2,
        display: 'flex',
        gap: 1,
        flexWrap: 'wrap',
        justifyContent: 'flex-start',
      }}
    >
      <Button
        variant="outlined"
        size="small"
        href={compareLink}
        endIcon={<KeyboardArrowDownIcon />}
        ref={comparisonRef}
        onClick={() => {
          setOpenComparisonMenu((prevOpen) => !prevOpen);
        }}
      >
        Add comparison
      </Button>
      <Menu
        anchorEl={comparisonRef.current}
        open={openComparisonMenu}
        onClose={closeComparisonMenu}
      >
        <MenuItem>Rerun test case with atest in ABTD</MenuItem>
        <MenuItem>Rerun test case with atest in acloud</MenuItem>
        <MenuItem>Rerun full module with atest</MenuItem>
      </Menu>
      <Button
        variant="outlined"
        size="small"
        endIcon={<KeyboardArrowDownIcon />}
        ref={rerunRef}
        onClick={() => {
          setOpenRerunMenu((prevOpen) => !prevOpen);
        }}
      >
        Rerun
      </Button>
      <Menu
        anchorEl={rerunRef.current}
        open={openRerunMenu}
        onClose={closeRerunMenu}
      >
        <MenuItem
          onClick={() => alert('Rerun functionality to be implemented')}
        >
          Rerun test case with atest in ABTD
        </MenuItem>
        <MenuItem
          onClick={() => alert('Rerun functionality to be implemented')}
        >
          Rerun test case with atest in acloud
        </MenuItem>
        <MenuItem
          onClick={() => alert('Rerun functionality to be implemented')}
        >
          Rerun full module with atest
        </MenuItem>
      </Menu>
      <Button
        variant="outlined"
        size="small"
        href={fileBugUrl}
        rel="noopener noreferrer"
        startIcon={<BugReportIcon />}
      >
        File bug
      </Button>
      {codesearchUrl ? (
        <Button
          variant="outlined"
          size="small"
          href={codesearchUrl}
          rel="noopener noreferrer"
          startIcon={<SourceIcon />}
        >
          View source file
        </Button>
      ) : (
        <Button
          variant="outlined"
          size="small"
          disabled
          startIcon={<SourceIcon />}
        >
          View source file
        </Button>
      )}
    </Box>
  );
}
