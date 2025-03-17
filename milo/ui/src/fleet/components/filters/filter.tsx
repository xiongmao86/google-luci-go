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

import AddIcon from '@mui/icons-material/Add';
import { Chip, colors } from '@mui/material';
import { useEffect, useMemo, useRef, useState } from 'react';

import { TextFilter } from '@/fleet/components/filters/text_filter';
import { MultiSelectFilter } from '@/fleet/components/multi_select_filter';
import { AddFilterDropdown } from '@/fleet/components/multi_select_filter/add_filter_dropdown';
import { OptionCategory, SelectedOptions } from '@/fleet/types';

import { FilterConfig, FilterType } from './filter_configs';

export function Filter({
  selectedOptions,
  onSelectedOptionsChange,
  anchorEl,
  setAnchorEL,
  anchorElInner,
  setAnchorELInner,
  openCategory,
  setOpenCategory,
  filterConfigs,
  isLoading,
}: {
  selectedOptions: SelectedOptions;
  onSelectedOptionsChange: (newSelectedOptions: SelectedOptions) => void;
  anchorEl: HTMLElement | null;
  setAnchorEL: React.Dispatch<React.SetStateAction<HTMLElement | null>>;
  anchorElInner: HTMLElement | null;
  setAnchorELInner: React.Dispatch<React.SetStateAction<HTMLElement | null>>;
  openCategory: string | undefined;
  setOpenCategory: React.Dispatch<React.SetStateAction<string | undefined>>;
  filterConfigs: FilterConfig[];
  isLoading: boolean;
}) {
  const [isMenuOpen, setIsMenuOpen] = useState(false);
  const [activeTextFilter, setActiveTextFilter] = useState<string | null>(null);
  const [activeMultiSelectFilter, setActiveMultiSelectFilter] = useState<
    string | null
  >(null);

  useState(selectedOptions);
  const searchInput = useRef<HTMLInputElement>(null);

  const handleFilterClick = (filterConfig: FilterConfig) => {
    if (filterConfig.type === FilterType.TextField) {
      setActiveTextFilter(filterConfig.key);
      setIsMenuOpen(false);
    } else if (filterConfig.type === FilterType.MultiSelect) {
      setActiveMultiSelectFilter(filterConfig.key);
    }
  };

  useEffect(() => {
    // The autofocus prop is not working
    // https://github.com/mui/material-ui/issues/40397
    if (anchorEl) {
      searchInput.current?.focus();
    }
  }, [anchorEl]);

  const filterOptions = useMemo(() => {
    return filterConfigs
      .filter((f) => f.type === FilterType.MultiSelect)
      .flatMap((f) => f.options) as OptionCategory[];
  }, [filterConfigs]);

  const handleClose = () => {
    setIsMenuOpen(false);
    setAnchorEL(null);
    setAnchorELInner(null);
    setOpenCategory(undefined);
  };

  console.log(filterConfigs);

  return (
    <div>
      <Chip
        onClick={(event) => {
          setAnchorEL(event.currentTarget);
          setIsMenuOpen(!isMenuOpen);
        }}
        label="Add filter"
        variant="outlined"
        icon={<AddIcon sx={{ color: colors.blue[600], width: 18 }} />}
      />
      {isMenuOpen && (
        <AddFilterDropdown
          filterOptions={filterOptions}
          selectedOptions={selectedOptions}
          onSelectedOptionsChange={onSelectedOptionsChange}
          onFilterClick={handleFilterClick}
          filterConfigs={filterConfigs}
          anchorEl={anchorEl}
          setAnchorEL={setAnchorEL}
          anchorElInner={anchorElInner}
          setAnchorELInner={setAnchorELInner}
          openCategory={openCategory}
          setOpenCategory={setOpenCategory}
          onClose={handleClose}
          isLoading={isLoading}
        />
      )}
      {activeTextFilter && (
        <TextFilter
          key={activeTextFilter}
          filterKey={activeTextFilter}
          value={(selectedOptions[activeTextFilter] as string[]) || []}
          onValueChange={(newValue) => {
            onSelectedOptionsChange({
              ...selectedOptions,
              [activeTextFilter]: newValue,
            });
          }}
          placeholder={`Enter ${activeTextFilter} filter values.`}
        />
      )}
      {activeMultiSelectFilter && (
        <MultiSelectFilter
          key={activeMultiSelectFilter}
          filterOptions={filterOptions}
          selectedOptions={selectedOptions}
          onSelectedOptionsChange={onSelectedOptionsChange}
          filterKey={activeMultiSelectFilter}
        />
      )}
      {Object.entries(selectedOptions).map(([key, value]) => {
        const filterConfig = filterConfigs?.find(
          (config) => config.key === key,
        );
        if (!filterConfig) return null;

        if (
          filterConfig.type === FilterType.TextField &&
          activeTextFilter !== key &&
          value.length > 0
        ) {
          return (
            <TextFilter
              key={key}
              filterKey={key}
              value={value as string[]}
              onValueChange={(newValue) => {
                if (newValue.length === 0) {
                  const newSelectedOptions = { ...selectedOptions };
                  delete newSelectedOptions[key];
                  onSelectedOptionsChange(newSelectedOptions);
                } else {
                  onSelectedOptionsChange({
                    ...selectedOptions,
                    [key]: newValue,
                  });
                }
              }}
              placeholder={`Enter ${key} filter values.`}
            />
          );
        }
        if (
          filterConfig.type === FilterType.MultiSelect &&
          activeMultiSelectFilter !== key &&
          value.length > 0
        ) {
          return (
            <MultiSelectFilter
              key={key}
              filterOptions={filterOptions}
              selectedOptions={selectedOptions}
              onSelectedOptionsChange={onSelectedOptionsChange}
              filterKey={key}
            />
          );
        }
        return null;
      })}
    </div>
  );
}
