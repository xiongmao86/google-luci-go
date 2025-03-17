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
  Box,
  Menu,
  MenuItem,
  MenuList,
  Skeleton,
  ClickAwayListener,
  Popper,
} from '@mui/material';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import { OptionCategory, SelectedOptions } from '@/fleet/types';
import { OptionValue } from '@/fleet/types/option';
import { fuzzySort, SortedElement } from '@/fleet/utils/fuzzy_sort';

import { hasAnyModifier, keyboardUpDownHandler } from '../../utils';
import { FilterChip } from '../filters/filter_chip';
import { OptionsMenu } from '../multi_select_filter/options_menu';
import { SearchInput } from '../search_input';

import { Footer } from './footer';

export function OptionsDropdown({
  anchorEl,
  open,
  onClose,
  option,
  selectedOptions,
  onSelectedOptionsChange,
  anchorOrigin,
  isLoading,
  handleDeleteOption,
}: {
  anchorEl: HTMLElement | null;
  open: boolean;
  onClose: () => void;
  option: OptionCategory;
  selectedOptions: SelectedOptions;
  onSelectedOptionsChange: (newSelectedOptions: SelectedOptions) => void;
  anchorOrigin: {
    vertical: 'top' | 'bottom';
    horizontal: 'left' | 'right' | 'center';
  };
  isLoading?: boolean;
  handleDeleteOption?: (optionValue: string) => void;
}) {
  const [tempSelectedOptions, setTempSelectedOptions] =
    useState(selectedOptions);

  useEffect(() => {
    setTempSelectedOptions(selectedOptions);
  }, [selectedOptions]);

  const options = useMemo(() => {
    return option.options ?? [];
  }, [option]);

  const selectedFilterChips = options
    .filter((o2) => tempSelectedOptions[option.value]?.includes(o2.value))
    .map((o2) => (
      <FilterChip
        key={o2.value}
        filterValue={o2.value}
        handleDeleteOption={handleDeleteOption}
        onRemove={() => {
          const newSelectedOptions = { ...tempSelectedOptions };
          newSelectedOptions[option.value] = newSelectedOptions[
            option.value
          ].filter((v) => v !== o2.value);
          setTempSelectedOptions(newSelectedOptions);
        }}
      />
    ));

  const applyOptions = useCallback(() => {
    onSelectedOptionsChange(tempSelectedOptions);
    onClose();
  }, [onClose, onSelectedOptionsChange, tempSelectedOptions]);

  const cancelOptions = useCallback(() => {
    setTempSelectedOptions(selectedOptions);
    onClose();
  }, [onClose, selectedOptions]);

  return (
    <Popper
      open={open}
      anchorEl={anchorEl}
      placement="bottom-start"
      disablePortal
    >
      <ClickAwayListener onClickAway={onClose}>
        <Menu
          anchorEl={anchorEl}
          open={open}
          onClose={onClose}
          MenuListProps={{
            onKeyDown: keyboardUpDownHandler,
            sx: {
              outline: 'none',
            },
          }}
          PaperProps={{
            sx: {
              boxShadow: '0px 4px 4px rgba(0, 0, 0, 0.25)',
              borderRadius: '8px',
            },
          }}
        >
          {isLoading ? (
            <Box
              sx={{
                height: 300,
                width: 258,
                px: '10px',
              }}
            >
              {Array.from({ length: 8 }).map((_, index) => (
                <Skeleton
                  key={`item-skeleton-${index}`}
                  variant="text"
                  height={36}
                  sx={{ width: '100%' }}
                />
              ))}
            </Box>
          ) : (
            <Box
              sx={{
                minHeight: 30,
                minWidth: 300,
              }}
            >
              <OptionsMenu
                elements={
                  options.map((el) => ({
                    el: el,
                    matches: [],
                    score: 1,
                  })) as SortedElement<OptionValue>[]
                }
                selectedElements={
                  new Set(tempSelectedOptions[option.value] ?? [])
                }
                flipOption={(value) =>
                  flipOption(
                    option.value,
                    value,
                    tempSelectedOptions,
                    setTempSelectedOptions,
                  )
                }
              />
            </Box>
          )}
          <Footer onCancelClick={cancelOptions} onApplyClick={applyOptions} />
        </Menu>
      </ClickAwayListener>
    </Popper>
  );
}

const flipOption = (
  parentValue: string,
  o2Value: string,
  tempSelectedOptions: SelectedOptions,
  setTempSelectedOptions: React.Dispatch<React.SetStateAction<SelectedOptions>>,
) => {
  const currentValues = tempSelectedOptions[parentValue] ?? [];

  const newValues = currentValues.includes(o2Value)
    ? currentValues.filter((v) => v !== o2Value)
    : currentValues.concat(o2Value);

  setTempSelectedOptions({
    ...(tempSelectedOptions ?? {}),
    [parentValue]: newValues,
  });
};
