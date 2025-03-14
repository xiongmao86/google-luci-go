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
import { Card, Chip, colors, MenuItem, MenuList } from '@mui/material';
import { useCallback, useEffect, useRef, useState } from 'react';

import { TextFilter } from '@/fleet/components/filters/text_filter';
import { SelectedOptions } from '@/fleet/types';

import { keyboardUpDownHandler } from '../../utils';

import {
  filterConfiguration,
  FilterConfig,
  FilterType,
} from './filter_configs';

export function Filter({
  selectedOptions,
  onSelectedOptionsChange,
  pageKey,
  anchorEl,
  setAnchorEL,
}: {
  selectedOptions: SelectedOptions;
  onSelectedOptionsChange: (newSelectedOptions: SelectedOptions) => void;
  pageKey: string;
  anchorEl: HTMLElement | null;
  setAnchorEL: React.Dispatch<React.SetStateAction<HTMLElement | null>>;
}) {
  const [isMenuOpen, setIsMenuOpen] = useState(false);
  const [activeTextFilter, setActiveTextFilter] = useState<string | null>(null);
  const [anchorElInner, setAnchorELInner] = useState<HTMLElement | null>(null);

  useState(selectedOptions);
  const searchInput = useRef<HTMLInputElement>(null);

  const handleFilterClick = (filterConfig: FilterConfig) => {
    if (filterConfig.type === FilterType.TextField) {
      setActiveTextFilter(filterConfig.key);
      setIsMenuOpen(false);
    }
  };

  useEffect(() => {
    // The autofocus prop is not working
    // https://github.com/mui/material-ui/issues/40397
    if (anchorEl) {
      searchInput.current?.focus();
    }
  }, [anchorEl]);

  const closeInnerMenu = useCallback(() => {
    anchorElInner?.focus();
    setAnchorELInner(null);
  }, [anchorElInner]);

  const closeMenu = () => {
    closeInnerMenu();
    setAnchorEL(null);
  };

  return (
    <div>
      <Chip
        onClick={() => setIsMenuOpen(!isMenuOpen)}
        label="Add filter"
        variant="outlined"
        icon={<AddIcon sx={{ color: colors.blue[600], width: 18 }} />}
      />
      {isMenuOpen && (
        <Card
          elevation={2}
          onClick={(e) => e.stopPropagation()}
          sx={{
            position: 'absolute',
            zIndex: 1300,
            ...getCardRefPosition(anchorEl),
          }}
        >
          <MenuList
            sx={{
              minWidth: 200,
              maxHeight: 300,
              overflow: 'auto',
            }}
            onKeyDown={(e) => {
              keyboardUpDownHandler(e);
              switch (e.key) {
                case 'Escape':
                  closeMenu();
              }
            }}
          >
            {filterConfiguration[pageKey].map((filterConfig) => (
              <MenuItem
                key={filterConfig.key}
                onClick={() => handleFilterClick(filterConfig)}
              >
                {filterConfig.key}
              </MenuItem>
            ))}
          </MenuList>
        </Card>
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
      {Object.entries(selectedOptions).map(([key, value]) => {
        const filterType = filterConfiguration[pageKey]?.find(
          (config) => config.key === key,
        )?.type;

        if (
          filterType === FilterType.TextField &&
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
        return null;
      })}
    </div>
  );
}

const getCardRefPosition = (anchorEl: HTMLElement | null) => {
  const anchorRect = anchorEl?.getBoundingClientRect();
  const anchorParentRect = anchorEl?.parentElement?.getBoundingClientRect();
  if (!anchorRect || !anchorParentRect) return {};

  return {
    left: `${anchorRect.left - (anchorParentRect?.left || 0)}px`,
    top: `${anchorEl?.parentElement?.getBoundingClientRect().height || anchorRect.height}px`,
  };
};
