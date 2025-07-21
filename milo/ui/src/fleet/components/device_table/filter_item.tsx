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

import FilterListIcon from '@mui/icons-material/FilterList';
import {
  ListItemIcon,
  MenuItem,
  Typography,
  CircularProgress,
  Box,
  Card,
} from '@mui/material';
import Popover from '@mui/material/Popover';
import { GridColumnMenuItemProps } from '@mui/x-data-grid';
import { useMemo, useState, useEffect } from 'react';

import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';

import { useDeviceDimensions } from '../../pages/device_list_page/use_device_dimensions';
import { OptionsMenu } from '../filter_dropdown/options_menu';
import {
  getFilters,
  filtersUpdater,
} from '../filter_dropdown/search_param_utils/search_param_utils';
import { Footer } from '../options_dropdown/footer';

export function FilterItem(props: GridColumnMenuItemProps) {
  const { onClick, colDef } = props;
  const [anchorEl, setAnchorEl] = useState<HTMLElement | null>(null);
  const { data: dimensionsData, isLoading } = useDeviceDimensions();
  const [searchParams, setSearchParams] = useSyncedSearchParams();

  const { dimensionValues, isFilterable, filterKey } = useMemo(() => {
    if (isLoading || !dimensionsData) {
      return { isFilterable: false };
    }

    const field = colDef.field;
    let dimensionValues: readonly string[] | undefined;
    let isLabel = false;

    if (dimensionsData.baseDimensions[field]) {
      dimensionValues = dimensionsData.baseDimensions[field].values;
    } else if (dimensionsData.labels[field]) {
      dimensionValues = dimensionsData.labels[field].values;
      isLabel = true;
    }

    if (!dimensionValues) {
      return { isFilterable: false };
    }

    return {
      dimensionValues: dimensionValues,
      isFilterable: true,
      filterKey: isLabel ? `labels.${field}` : field,
    };
  }, [isLoading, dimensionsData, colDef.field]);

  const [selectedValues, setSelectedValues] = useState<Set<string>>(new Set());

  useEffect(() => {
    if (filterKey) {
      const existingFilters = getFilters(searchParams).filters || {};
      setSelectedValues(new Set(existingFilters[filterKey] || []));
    }
  }, [filterKey, searchParams]);

  const handleOpen = (event: React.MouseEvent<HTMLElement>) => {
    setAnchorEl(event.currentTarget);
  };

  const handleClose = (e: React.MouseEvent<HTMLButtonElement> | unknown) => {
    setAnchorEl(null);
    if (filterKey) {
      const existingFilters = getFilters(searchParams).filters || {};
      setSelectedValues(new Set(existingFilters[filterKey] || []));
    }
    // Close the parent column menu. The event may be a generic object
    // from the Popover's onClose, so we can't pass it directly.
    onClick(e as React.MouseEvent<HTMLElement>);
  };

  const handleApply = (e: React.MouseEvent<HTMLButtonElement>) => {
    if (!filterKey) return;
    const existingFilters = getFilters(searchParams).filters || {};
    const newFilters = {
      ...existingFilters,
      [filterKey]: Array.from(selectedValues),
    };

    if (selectedValues.size === 0) {
      delete newFilters[filterKey];
    }

    setSearchParams(filtersUpdater(newFilters));
    handleClose(e);
  };

  const flipOption = (value: string) => {
    const newSelectedValues = new Set(selectedValues);
    if (newSelectedValues.has(value)) {
      newSelectedValues.delete(value);
    } else {
      newSelectedValues.add(value);
    }
    setSelectedValues(newSelectedValues);
  };

  const open = Boolean(anchorEl);

  return (
    <div>
      <MenuItem onClick={handleOpen} disabled={!isFilterable}>
        <ListItemIcon>
          <FilterListIcon fontSize="small" />
        </ListItemIcon>
        <Typography variant="inherit">Filter</Typography>
      </MenuItem>
      <Popover
        open={open}
        anchorEl={anchorEl}
        onClose={handleClose}
        anchorOrigin={{
          vertical: 'bottom',
          horizontal: 'left',
        }}
      >
        <Card sx={{ width: 300 }}>
          {isLoading ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', p: 2 }}>
              <CircularProgress />
            </Box>
          ) : (
            isFilterable &&
            dimensionValues &&
            filterKey && (
              <>
                <div css={{ maxHeight: 400, overflowY: 'auto' }}>
                  <OptionsMenu
                    elements={dimensionValues.map((v) => ({
                      el: { value: v, label: v },
                      score: 0,
                      matches: [],
                    }))}
                    selectedElements={selectedValues}
                    flipOption={flipOption}
                  />
                </div>
                <Footer
                  onApplyClick={handleApply}
                  onCancelClick={handleClose}
                />
              </>
            )
          )}
        </Card>
      </Popover>
    </div>
  );
}
