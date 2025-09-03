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

import DeleteForeverIcon from '@mui/icons-material/DeleteForever';
import RestoreIcon from '@mui/icons-material/Restore';
import SaveIcon from '@mui/icons-material/Save';
import {
  Paper,
  Button,
  Menu,
  MenuItem,
  Modal,
  TextField,
  Typography,
} from '@mui/material';
import { uniqueId } from 'lodash-es';
import { useMemo, useRef, useState } from 'react';
import { useLocalStorage } from 'react-use';

import { DIMENSION_SEPARATOR } from '@/fleet/constants/dimension_separator';
import { colors } from '@/fleet/theme/colors';
import { OptionCategory, SelectedOptions } from '@/fleet/types';

import { stringifyFilters } from '../search_param_utils/search_param_utils';

import { StringOnlyFilterButton } from './string_only_filter_button';
import { StringOnlySelectedChip } from './string_only_selected_chip';

/**
 * @deprecated This component will be removed when all pages are migrated to go/fleet-console-unified-filter-bar
 */
export const FilterBarOld = ({
  filterOptions,
  selectedOptions,
  onSelectedOptionsChange,
  isLoading,
  commonOptions,
  localStorageKey,
}: {
  filterOptions: OptionCategory[];
  selectedOptions: SelectedOptions;
  onSelectedOptionsChange: (newSelectedOptions: SelectedOptions) => void;
  isLoading?: boolean;
  commonOptions?: string[];
  localStorageKey?: string;
}) => {
  const sortedFilterOptions = useMemo(
    () => elevateSelectedFiltersToTheTop(filterOptions, selectedOptions),
    [filterOptions, selectedOptions],
  );

  return (
    <div
      css={{
        display: 'flex',
        justifyContent: 'space-between',
        width: '100%',
      }}
    >
      <div
        css={{
          display: 'flex',
          alignItems: 'center',
          gap: 8,
          flexWrap: 'wrap',
        }}
      >
        <StringOnlyFilterButton
          filterOptions={sortedFilterOptions}
          selectedOptions={selectedOptions}
          onSelectedOptionsChange={onSelectedOptionsChange}
          isLoading={isLoading}
          commonOptions={commonOptions}
        />
        {Object.entries(selectedOptions).map(
          ([optionKey, optionValues]) =>
            optionValues?.length > 0 && (
              <StringOnlySelectedChip
                key={`selected-chip-${optionKey}`}
                filterOptions={sortedFilterOptions}
                isLoading={isLoading ?? false}
                onSelectedOptionsChange={onSelectedOptionsChange}
                selectedOptions={selectedOptions}
                optionKey={optionKey}
                optionValues={optionValues}
                dimensionSeparator={DIMENSION_SEPARATOR}
              />
            ),
        )}
      </div>
      {localStorageKey && (
        <SaveMenu
          localStorageKey={localStorageKey}
          selectedOptions={selectedOptions}
          onSelectedOptionsChange={onSelectedOptionsChange}
        />
      )}
    </div>
  );
};

function SaveMenu({
  localStorageKey,
  selectedOptions,
  onSelectedOptionsChange,
}: {
  localStorageKey: string;
  selectedOptions: SelectedOptions;
  onSelectedOptionsChange: (newSelectedOptions: SelectedOptions) => void;
}) {
  const [openMenu, setOpenMenu] = useState(false);
  const anchorRef = useRef<SVGSVGElement>(null);

  const [openModal, setOpenModal] = useState(false);

  const [newFilterName, setNewFilterName] = useState(
    stringifyFilters(selectedOptions),
  );

  const [savedFilters, setSavedFilters] = useLocalStorage<
    { name: string; filters: SelectedOptions; id: string }[]
  >('fleet-saved-filters-' + localStorageKey, []);

  return (
    <div css={{ marginTop: '8px', display: 'flex', gap: '2px' }}>
      <RestoreIcon
        css={{ color: colors.blue[500] }}
        ref={anchorRef}
        onClick={() => setOpenMenu((x) => !x)}
      />
      <Menu
        open={openMenu}
        anchorEl={anchorRef.current}
        onClose={() => setOpenMenu(false)}
      >
        {!savedFilters ||
          (savedFilters.length === 0 && (
            <MenuItem>
              <Typography variant="caption" color={colors.grey[600]}>
                {' '}
                no filter saved
              </Typography>
            </MenuItem>
          ))}
        {savedFilters?.map(({ id, filters, name }) => {
          return (
            <MenuItem
              key={name}
              onClick={() => onSelectedOptionsChange(filters)}
              css={{}}
            >
              <Typography
                css={{
                  maxWidth: '200px',
                  textOverflow: 'ellipsis',
                  overflow: 'hidden',
                  marginRight: '8px',
                }}
              >
                {name}
              </Typography>
              <DeleteForeverIcon
                onClick={() =>
                  setSavedFilters((old) => old?.filter((o) => o.id !== id))
                }
              />
            </MenuItem>
          );
        })}
      </Menu>
      <Modal
        open={openModal}
        onClose={() => setOpenModal(false)}
        aria-labelledby="modal-modal-title"
        aria-describedby="modal-modal-description"
      >
        <Paper
          sx={{
            position: 'absolute',
            top: '50%',
            left: '50%',
            transform: 'translate(-50%, -50%)',
            width: 400,
            height: 200,
            bgcolor: 'background.paper',
            p: 4,
            borderRadius: 4,
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'space-between',
          }}
        >
          <Typography variant="h3">Save current filters</Typography>

          <TextField
            id="standard-basic"
            label="Filter name"
            variant="standard"
            onChange={(e) => setNewFilterName(e.target.value)}
            value={newFilterName}
            sx={{ marginBottom: '30px' }}
          />

          <div
            css={{
              display: 'flex',
              flexDirection: 'row-reverse',
              width: '100%',
              gap: '16px',
            }}
          >
            <Button
              disableElevation
              variant="contained"
              onClick={() => {
                setSavedFilters([
                  ...(savedFilters ?? []),
                  {
                    id: uniqueId(),
                    name: newFilterName,
                    filters: selectedOptions,
                  },
                ]);
                setOpenModal(false);
              }}
              tabIndex={-1}
              disabled={newFilterName === ''}
            >
              Apply
            </Button>
            <Button
              disableElevation
              onClick={() => setOpenModal(false)}
              tabIndex={-1}
            >
              Cancel
            </Button>
          </div>
        </Paper>
      </Modal>

      <SaveIcon
        css={{ color: colors.blue[500] }}
        onClick={() => setOpenModal(true)}
      />
    </div>
  );
}

function elevateSelectedFiltersToTheTop(
  filterOptions: OptionCategory[],
  selectedOptions: SelectedOptions,
): OptionCategory[] {
  // Unselected filters are also considered for reorganizing,
  // as they are included in the selectedOptions with an empty array.
  return filterOptions.map((filter) => {
    if (filter.value in selectedOptions) {
      filter.options.sort((a, b) => {
        const aIsSelected = selectedOptions[filter.value].includes(a.value);
        const bIsSelected = selectedOptions[filter.value].includes(b.value);
        if (aIsSelected && !bIsSelected) return -1;
        if (!aIsSelected && bIsSelected) return 1;

        return a.value.localeCompare(b.value);
      });
    }

    return filter;
  });
}
