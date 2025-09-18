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
import HelpOutlineIcon from '@mui/icons-material/HelpOutline';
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
    if (getInvocationTag(invocation.tags, 'local_test_runner') === 'atest') {
      return true;
    }
    return false;
  };

  // TODO(b/445559255): add logic here for when module level page can be shown. For now, always show it.
  /**
   * Determines whether to show the atest command for a module.
   *
   * If the test result is not at the module level, the command would be
   * different than the normal atest command, so show it.
   */
  const showAtestModuleRerun = () => {
    return true;
  };

  // TODO(b/445811111): Add this functionality when invocation data has been migrated. For now, don't show the button option.
  /**
   * Determines whether to show the atest command for acloud. If the target is a
   * virtual target, then show the command.
   */
  const showAtestAcloudRerun = () => {
    return false;
  };

  const copyRerunTest = () => {
    const text = getAtestCommand();
    if (text) {
      copy(text);
    }
    setSnackbarOpen(true);
    handleCloseMenu();
  };

  const copyRerunModule = () => {
    const text = getAtestCommand({ moduleOnly: true });
    if (text) {
      copy(text);
    }
    setSnackbarOpen(true);
    handleCloseMenu();
  };

  function getAtestCommand(params?: {
    moduleOnly?: boolean;
    omitAtest?: boolean;
    omitExtraArgs?: boolean;
  }): string | null {
    const moduleName = testVariant?.testIdStructured?.moduleName || undefined;
    const testIdStructured = testVariant?.testIdStructured || undefined;
    if (moduleName === undefined) {
      return null;
    }
    let command = `${(params?.omitAtest ?? false) ? '' : 'atest '}${moduleName}`;
    if (!params?.moduleOnly) {
      let testClass = testIdStructured?.coarseName ?? '';
      const testMethod = testIdStructured?.fineName ?? '';
      if (testClass !== '' || testMethod !== '') {
        if (testClass.endsWith('.*')) {
          // Handle package aggregate
          testClass = testClass.slice(0, testClass.length - 2);
        }
        command = `${command}:${testClass}`;
        if (testMethod !== '') {
          command = `${command}#${testMethod}`;
        }
      }
    }
    if (!params?.omitExtraArgs) {
      const extraArgs: string[] = [];
      for (const [key, value] of Object.entries(
        testIdStructured?.moduleVariant?.def ?? [],
      )) {
        if (key === 'module-abi') {
          extraArgs.push(`--abi ${value ?? ''}`);
        }
        if (key === 'module-param' && value === 'instant') {
          extraArgs.push('--instant');
        }
      }
      if (extraArgs.length > 0) {
        command = `${command} -- ${extraArgs.join(' ')}`;
      }
    }
    return command;
  }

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

  const sourceRef = invocation.sourceSpec?.sources?.gitilesCommit?.ref;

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

  // TODO(b/445559255): conditionally render 'test case' or 'module' in rerun button labels when module page available.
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
        showAtestRerun() ? (
          <>
            <Button
              variant="outlined"
              size="small"
              endIcon={<ArrowDropDownIcon sx={{ p: 0, m: 0 }} />}
              aria-controls={menuOpen ? 'rerun-menu' : undefined}
              aria-haspopup="true"
              aria-expanded={menuOpen ? 'true' : undefined}
              data-testid="rerun-dropdown"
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
              {showAtestAcloudRerun() && (
                <MenuItem>
                  <Typography
                    variant="body2"
                    sx={{ fontWeight: 'bold', color: '#1A73E8' }}
                  >
                    Rerun test case with atest in acloud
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
          <>
            <Button
              variant="outlined"
              size="small"
              sx={{ opacity: 0.5 }}
              endIcon={
                <HelpOutlineIcon
                  sx={{ m: 0, p: 0 }}
                  style={{ color: '#bdbdbd' }}
                />
              }
            >
              <a
                href="http://go/android-test-investigate-docs#common-debug-actions"
                target="_blank"
                rel="noreferrer"
                style={{ textDecoration: 'none', color: 'grey' }}
              >
                Rerun test case locally
              </a>
            </Button>
          </>
        )
      ) : (
        <Button
          data-testid="rerun-button"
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
