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

import ArrowDropDownIcon from '@mui/icons-material/ArrowDropDown';
import {
  Box,
  Button,
  Menu,
  MenuItem,
  Snackbar,
  Typography,
} from '@mui/material';
import copy from 'copy-to-clipboard';
import { useMemo, useState } from 'react';

import { HtmlTooltip } from '@/common/components/html_tooltip';
import { InstructionDialog } from '@/common/components/instruction_hint/instruction_dialog';
import { pairsToPlaceholderDict } from '@/common/tools/instruction/instruction_utils';
import { useInvocation, useTestVariant } from '@/test_investigation/context';

import {
  constructFileBugUrl,
  constructCodesearchUrl,
  getVariantValue,
  isAndroidInvocation,
  getInvocationTag,
} from '../../../utils/test_info_utils';

import { SourceInfoTooltipContent } from './source_info_tooltip_content';

export function OverviewActionsSection() {
  const testVariant = useTestVariant();
  const invocation = useInvocation();

  const builder = getVariantValue(testVariant.variant, 'builder');
  const [open, setOpen] = useState(false);
  const [snackbarOpen, setSnackbarOpen] = useState(false);
  const isAndroid = isAndroidInvocation(invocation.name);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const menuOpen = Boolean(anchorEl);

  const handleClickMenu = (event: React.MouseEvent<HTMLButtonElement>) => {
    setAnchorEl(event.currentTarget);
  };
  const handleCloseMenu = () => {
    setAnchorEl(null);
  };

  /**
   * Determine whether to show the atest command. This is used for providing
   * additional derived atest commands such as the command with acloud.
   */
  const showAtestRerun = () => {
    if (
      getInvocationTag(invocation.tags, 'name') === 'local_test_runner' &&
      getInvocationTag(invocation.tags, 'value') === 'atest'
    ) {
      return true;
    }
    return false;
  };

  const showAtestAbtdRerun = () => {
    const isValidBranch = testVariant.variant?.def['branch'] === 'git_main';
    const VALID_TARGETS = ['cf', 'oriole', 'husky'];
    const target = testVariant.variant?.def['target'] ?? '';
    const isValidTarget = VALID_TARGETS.some((t) => target.includes(t));

    const hasTestMappingSource =
      testVariant.variant?.def['name'] === 'test_mapping_source';
    const testName = invocation?.name ?? '';
    const hasTestMappingName =
      testName.includes('test-mapping') || testName.includes('test_mapping');

    return (
      isValidBranch &&
      isValidTarget &&
      (hasTestMappingSource || hasTestMappingName)
    );
  };

  /**
   * Determines whether to show the atest command for a module.
   *
   * If the test result is not at the module level, the command would be
   * different than the normal atest command, so show it.
   */
  const showAtestModuleRerun = () => {
    if (!showAtestRerun()) {
      return false;
    }
    const module = testVariant?.testIdStructured?.moduleName ?? undefined;
    return !!module;
  };

  const copyRerunTest = () => {
    const testIdStructured = testVariant?.testIdStructured || undefined;
    const coarseName = testIdStructured?.coarseName || undefined;
    const fineName = testIdStructured?.fineName || undefined;
    const module = testIdStructured?.moduleName || undefined;
    const caseName = testIdStructured?.caseName || undefined;
    if (
      coarseName === undefined ||
      fineName === undefined ||
      module === undefined ||
      caseName === undefined
    ) {
      return;
    }
    const text = `atest ${module}:${coarseName}.${fineName}#${caseName} -- --abi arm64-v8a`;
    copy(text);
    setSnackbarOpen(true);
    handleCloseMenu();
  };

  const copyRerunModule = () => {
    const testIdStructured = testVariant?.testIdStructured || undefined;
    const module = testIdStructured?.moduleName || undefined;
    if (module === undefined) return;
    const text = `atest ${module} -- --abi arm64-v8a`;
    copy(text);
    setSnackbarOpen(true);
    handleCloseMenu();
  };
  const VIRTUAL_TARGET_PREFIXES = [
    'aosp_cf_',
    'cf_',
    'cuttlestone_',
    'gce_',
    'widevine_rikers_devWb_protected_cf_',
    'widevine_rikers_devWb_unprotected_cf_',
    'widevine_rikers_dev_protected_cf_',
    'widevine_rikers_dev_unprotected_cf_',
    'widevine_rikers_dogfood_protected_cf_',
    'widevine_rikers_dogfood_unprotected_cf_',
    'widevine_rikers_release_protected_cf_',
    'widevine_rikers_release_unprotected_cf_',
    'wvr_devWb_protected_cf_',
    'wvr_devWb_unprotected_cf_',
    'wvr_dev_protected_cf_',
    'wvr_dev_unprotected_cf_',
    'wvr_dogfood_protected_cf_',
    'wvr_dogfood_unprotected_cf_',
    'wvr_release_protected_cf_',
    'wvr_release_unprotected_cf_',
  ];

  /**
   * Determines if the target passed can be booted on acloud or not.
   */
  function isVirtualTarget(targetName: string | null | undefined) {
    if (!targetName) {
      return false;
    }

    return VIRTUAL_TARGET_PREFIXES.some((prefix) =>
      targetName.startsWith(prefix),
    );
  }
  /**
   * Determines whether to show the atest command for acloud. If the target is a
   * virtual target, then show the command.
   */
  const showAtestAcloudRerun = () => {
    if (!showAtestRerun()) {
      return false;
    }
    return isVirtualTarget(testVariant.variant?.def['target']);
  };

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

  const testLocation = testVariant.testMetadata?.location;
  const codesearchUrl = useMemo(
    () => constructCodesearchUrl(testLocation),
    [testLocation],
  );

  const instructionPlaceHolderData = () => {
    const resultBundle = testVariant.results || [];
    const tagDict = pairsToPlaceholderDict(resultBundle[0].result.tags);
    return {
      test: {
        id: testVariant.testId,
        metadata: testVariant.testMetadata || {},
        variant: testVariant.variant?.def || {},
        tags: tagDict,
      },
    };
  };

  return (
    <Box
      sx={{
        display: 'flex',
        gap: 1,
        flexWrap: 'wrap',
        justifyContent: 'flex-start',
      }}
    >
      {isAndroid ? (
        <>
          <Button
            variant="outlined"
            size="small"
            endIcon={<ArrowDropDownIcon sx={{ p: 0, m: 0 }} />}
            aria-controls={menuOpen ? 'rerun-menu' : undefined}
            aria-haspopup="true"
            aria-expanded={menuOpen ? 'true' : undefined}
            onClick={handleClickMenu}
          >
            Rerun
          </Button>
          <Menu
            id="basic-menu"
            anchorEl={anchorEl}
            open={menuOpen}
            onClose={handleCloseMenu}
            slotProps={{
              list: {
                'aria-labelledby': 'basic-button',
              },
            }}
          >
            <MenuItem onClick={copyRerunTest}>
              <Typography
                variant="body2"
                sx={{ fontWeight: 'bold', color: '#1A73E8' }}
              >
                Rerun test case with atest
              </Typography>
            </MenuItem>
            {showAtestModuleRerun() && (
              <MenuItem onClick={copyRerunModule}>
                <Typography
                  variant="body2"
                  sx={{ fontWeight: 'bold', color: '#1A73E8' }}
                >
                  Rerun full module with atest
                </Typography>
              </MenuItem>
            )}
            {showAtestAbtdRerun() && (
              <MenuItem onClick={copyRerunModule}>
                <Typography
                  variant="body2"
                  sx={{ fontWeight: 'bold', color: '#1A73E8' }}
                >
                  Rerun test with ABTD
                </Typography>
              </MenuItem>
            )}
            {showAtestAbtdRerun() && (
              <MenuItem onClick={copyRerunModule}>
                <Typography
                  variant="body2"
                  sx={{ fontWeight: 'bold', color: '#1A73E8' }}
                >
                  Rerun test with ABTD
                </Typography>
              </MenuItem>
            )}
            {showAtestAcloudRerun() && (
              <MenuItem onClick={copyRerunModule}>
                <Typography
                  variant="body2"
                  sx={{ fontWeight: 'bold', color: '#1A73E8' }}
                >
                  Rerun test with atest in acloud
                </Typography>
              </MenuItem>
            )}
          </Menu>
          <Snackbar
            open={snackbarOpen}
            autoHideDuration={3000}
            onClose={() => setSnackbarOpen(false)}
            message="atest command copied"
          />
        </>
      ) : (
        <Button
          variant="outlined"
          size="small"
          onClick={() => {
            setOpen(true);
          }}
        >
          Rerun
        </Button>
      )}
      {testVariant.instruction?.instruction && (
        <InstructionDialog
          open={open}
          onClose={(e) => {
            setOpen(false);
            e.stopPropagation();
          }}
          title={'rerun instructions'}
          instructionName={testVariant.instruction?.instruction}
          placeholderData={instructionPlaceHolderData()}
        />
      )}
      <Button
        variant="outlined"
        size="small"
        href={fileBugUrl}
        rel="noopener noreferrer"
        target="_blank"
      >
        File bug
      </Button>
      {codesearchUrl ? (
        <HtmlTooltip
          title={
            <SourceInfoTooltipContent
              testLocation={testLocation}
              sourceRef={sourceRef}
              codesearchUrl={codesearchUrl}
            />
          }
          arrow
        >
          <Button
            variant="outlined"
            size="small"
            href={codesearchUrl}
            rel="noopener noreferrer"
            target="_blank"
          >
            View source file
          </Button>
        </HtmlTooltip>
      ) : (
        <Button variant="outlined" size="small" disabled>
          View source file
        </Button>
      )}
    </Box>
  );
}
