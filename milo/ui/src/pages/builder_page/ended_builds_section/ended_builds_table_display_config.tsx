// Copyright 2023 The LUCI Authors.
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
  Box,
  FormControl,
  MenuItem,
  Select,
  SelectChangeEvent,
  Typography,
} from '@mui/material';
import { action } from 'mobx';
import { observer } from 'mobx-react-lite';
import { useCallback } from 'react';

import { useStore } from '@/common/store';
import { ExpandableEntriesStateInstance } from '@/common/store/expandable_entries_state';
import { SummaryDisplayOption } from '@/common/store/user_config/builder_page_config';

const BUILD_ENTRY_OPTION_LABEL_MAP = Object.freeze({
  [SummaryDisplayOption.CollapseByDefault]: 'Collapse by Default',
  [SummaryDisplayOption.ExpandByDefault]: 'Expand by Default',
  [SummaryDisplayOption.Inline]: 'Inline',
});

const BUILD_ENTRY_OPTIONS_ORDER = Object.freeze([
  SummaryDisplayOption.CollapseByDefault,
  SummaryDisplayOption.ExpandByDefault,
  SummaryDisplayOption.Inline,
]);

export interface EndedBuildsTableDisplayConfigProps {
  readonly tableState: ExpandableEntriesStateInstance;
}

export const EndedBuildsTableDisplayConfig = observer(
  ({ tableState }: EndedBuildsTableDisplayConfigProps) => {
    const config = useStore().userConfig.builderPage;

    const handleSummaryOptionChange = useCallback(
      (e: SelectChangeEvent<SummaryDisplayOption>) => {
        // Wrap the function in an action to avoid triggering two update cycles.
        // Use `action` in the body of the function passed to `useCallback`
        // instead of wrapping that function to allow eslint determine the
        // dependency list.
        action(() => {
          config.setSummaryDisplayOption(
            e.target.value as SummaryDisplayOption
          );
          tableState.toggleAll(
            e.target.value === SummaryDisplayOption.ExpandByDefault
          );
        })();
      },
      [config, tableState]
    );

    return (
      <Box>
        <Box
          sx={{
            display: 'inline-grid',
            gridTemplateColumns: 'auto 1fr',
            gap: 1,
            ml: 2,
          }}
        >
          <Typography
            component="span"
            sx={{
              display: 'inline-flex',
              justifyContent: 'center',
              alignContent: 'center',
              flexDirection: 'column',
              fontSize: '14px',
            }}
          >
            Summary:
          </Typography>
          <FormControl sx={{ width: 200 }} size="small">
            <Select
              value={config.summaryDisplayOption}
              onChange={handleSummaryOptionChange}
              MenuProps={{ disablePortal: true }}
              sx={{
                fontSize: '14px',
                '& .MuiSelect-select': {
                  padding: '0.27rem 0.5rem',
                },
              }}
            >
              {BUILD_ENTRY_OPTIONS_ORDER.map((option) => (
                <MenuItem key={option} value={option} sx={{ fontSize: '14px' }}>
                  {BUILD_ENTRY_OPTION_LABEL_MAP[option]}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
        </Box>
      </Box>
    );
  }
);
