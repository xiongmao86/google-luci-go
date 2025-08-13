/* eslint-disable jsx-a11y/no-static-element-interactions */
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

import ArrowRightIcon from '@mui/icons-material/ArrowRight';
import {
  Backdrop,
  Box,
  Card,
  Divider,
  MenuItem,
  MenuList,
  Skeleton,
  Typography,
} from '@mui/material';
import { useEffect, useRef, useState } from 'react';

import { colors } from '@/fleet/theme/colors';
import { hasAnyModifier, keyboardUpDownHandler } from '@/fleet/utils';
import { SortedElement } from '@/fleet/utils/fuzzy_sort';

import { HighlightCharacter } from '../highlight_character';
import { Footer } from '../options_dropdown/footer';
import { SearchInput } from '../search_input';

export interface OptionComponentHandle {
  focus: () => void;
}

export type OptionComponentProps<T> = {
  searchQuery: string;
  onSearchBarFocus?: () => void;
  optionComponentProps: T;
};

export type OptionComponent<T> = React.ForwardRefExoticComponent<
  OptionComponentProps<T> & React.RefAttributes<OptionComponentHandle>
>;

/**
 * @deprecated this type will be replaced with FilterCategoryData one all pages are migrated to go/fleet-console-unified-filter-bar
 */
export type FilterCategoryDataOld<T> = {
  value: string;
  label: string;
  getSearchScore: (searchQuery: string) => {
    score: number;
    matches: number[];
  };
  optionsComponent: OptionComponent<T>;
  optionsComponentProps: T;
};

interface FilterDropdownProps<T> {
  filterOptions: FilterCategoryDataOld<T>[];
  onApply: () => void;
  anchorEl: HTMLElement | null;
  setAnchorEL: React.Dispatch<React.SetStateAction<HTMLElement | null>>;
  isLoading?: boolean;
  commonOptions?: string[];
}

/**
 * @deprecated The old filter dropdown component containing the search bar.
 * Will be replaced after all pages are migrated to go/fleet-console-unified-filter-bar
 */
export function FilterDropdownOld<T>({
  filterOptions,
  onApply,
  anchorEl,
  setAnchorEL,
  isLoading,
  commonOptions,
}: FilterDropdownProps<T>) {
  const [openCategory, setOpenCategory] = useState<
    { value: string; anchor: HTMLElement } | undefined
  >();
  const [searchQuery, setSearchQuery] = useState('');

  const searchInput = useRef<HTMLInputElement>(null);

  const openCategoryRef = useRef<OptionComponentHandle>(null);
  const firstElementRef = useRef<HTMLLIElement>(null);

  if (firstElementRef.current) {
    firstElementRef.current.onkeydown = (e) => {
      keyboardUpDownHandler(
        e as unknown as React.KeyboardEvent<Element>,
        undefined,
        () => {
          searchInput.current?.focus();
          e.preventDefault();
          e.stopPropagation();
        },
      );
    };
  }

  useEffect(() => {
    // The autofocus prop is not working
    // https://github.com/mui/material-ui/issues/40397
    if (anchorEl) {
      searchInput.current?.focus();
    }
  }, [anchorEl]);

  useEffect(() => {
    if (openCategory) {
      setTimeout(() => {
        openCategoryRef.current?.focus();
      });
    }
  }, [openCategory]);

  const closeInnerMenu = () => {
    setOpenCategory(undefined);
  };

  const closeMenu = () => {
    setSearchQuery('');
    closeInnerMenu();
    setAnchorEL(null);
  };

  const applyOptions = () => {
    closeMenu();
    onApply();
  };

  const filterResults = filterOptions
    .map((option) => {
      const searchScore = option.getSearchScore(searchQuery);

      return {
        el: option,
        score: searchScore.score,
        matches: searchScore.matches,
      } as SortedElement<FilterCategoryDataOld<T>>;
    })
    .filter((a) => searchQuery === '' || a.score > 0)
    .sort((a, b) => b.score - a.score);

  if (
    openCategory &&
    !filterResults.find((result) => result.el.value === openCategory.value)
  ) {
    closeInnerMenu();
  }

  const otherFilterResults = commonOptions
    ? filterResults.filter((option) => !commonOptions.includes(option.el.value))
    : filterResults;

  const commonFilterResults =
    commonOptions &&
    filterResults?.filter((option) => commonOptions.includes(option.el.value));

  const onSearchQueryChange = (newValue: string) => {
    const parts = newValue.split(':');
    const categoryName = openCategory?.value.replace('labels.', '');
    if (
      parts.length < 2 &&
      openCategory &&
      newValue.length > searchQuery.length &&
      parts[0] !== categoryName // if we are already searching within a given category we don't need to run autocomplete
    ) {
      setSearchQuery(categoryName + ':' + newValue[newValue.length - 1]);
    } else {
      if (parts.length < 2) {
        // while editing the search if there is no category name present - close the open category
        // this gets rid of edge cases where you have an open category, but are editing the name of the category in search
        setOpenCategory(undefined);
      }
      setSearchQuery(newValue);
    }
  };

  const handleRandomTextInput: (e: React.KeyboardEvent<HTMLElement>) => void = (
    e: React.KeyboardEvent<HTMLElement>,
  ) => {
    // allows for 'select all' (ctrl/cmd + a)
    if (hasAnyModifier(e) && e.key === 'a') {
      searchInput.current?.focus();
      return;
    }
    if (/^[a-zA-Z0-9]\b/.test(e.key) && !hasAnyModifier(e)) {
      // allow user to search when any alphanumeric key has been pressed
      searchInput.current?.focus();
      onSearchQueryChange(searchQuery + e.key);
      e.preventDefault(); // Avoid race condition to type twice in the input
    }
  };

  const renderOpenCategory = () => {
    if (!openCategory) return <></>;

    const openCategoryData = filterOptions.find(
      (option) => option.value === openCategory.value,
    )!;

    const OptionComponent = openCategoryData.optionsComponent;

    return (
      <Card onClick={(e) => e.stopPropagation()}>
        <div
          onKeyDown={(e: React.KeyboardEvent<HTMLDivElement>) => {
            if (e.key === 'Tab') {
              closeMenu();
            }
            if (e.key === 'Escape' || e.key === 'ArrowLeft') {
              openCategory.anchor.focus();
              closeInnerMenu();
            }
            if (e.key === 'Enter' && e.ctrlKey) {
              applyOptions();
            }
            if (e.key === 'Backspace') {
              onSearchQueryChange(searchQuery.slice(0, searchQuery.length - 1));
              searchInput.current?.focus();
              e.preventDefault();
            }
            if (e.key === 'Delete' || e.key === 'Cancel') {
              setSearchQuery('');
              searchInput.current?.focus();
            }

            handleRandomTextInput(e);
          }}
        >
          <OptionComponent
            ref={openCategoryRef}
            key={openCategoryData.value}
            searchQuery={searchQuery}
            optionComponentProps={openCategoryData.optionsComponentProps}
            onSearchBarFocus={() => {
              searchInput.current?.focus();
            }}
          />
          <Footer
            onCancelClick={closeMenu}
            onApplyClick={() => {
              applyOptions();
            }}
          />
        </div>
      </Card>
    );
  };

  let firstOption = true;

  const renderOption = (
    searchResult: SortedElement<FilterCategoryDataOld<T>>,
  ) => {
    const parent = searchResult;
    const parentMatches = parent.matches;

    const refProps = firstOption ? { ref: firstElementRef } : {};
    firstOption = false;

    return (
      <MenuItem
        {...refProps}
        onClick={(event) => {
          // The onClick fires also when closing the menu
          if (openCategory?.value !== parent.el.value) {
            setOpenCategory({
              value: parent.el.value,
              anchor: event.currentTarget,
            });
          } else {
            setOpenCategory(undefined);
          }
        }}
        onKeyDown={(e) => {
          if (e.key === 'ArrowRight') {
            if (openCategory?.value === parent.el.value) {
              openCategoryRef.current?.focus();
            } else {
              setOpenCategory({
                value: parent.el.value,
                anchor: e.currentTarget,
              });
            }
          }
          if (e.key === 'ArrowLeft') {
            setOpenCategory(undefined);
          }
        }}
        key={`item-${parent.el.value}`}
        disableRipple
        selected={openCategory?.value === parent.el.value}
        sx={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          width: '100%',
          minHeight: 'auto',
        }}
      >
        <HighlightCharacter variant="body2" highlightIndexes={parentMatches}>
          {parent.el.label}
        </HighlightCharacter>
        <ArrowRightIcon />
      </MenuItem>
    );
  };

  return (
    <>
      <Backdrop
        open={!!anchorEl}
        onClick={() => {
          closeMenu();
        }}
        invisible={true}
        sx={{
          zIndex: 2,
        }}
      ></Backdrop>
      <div
        css={{
          zIndex: 3,
          position: 'absolute',
          display: anchorEl === null ? 'none' : 'block',
        }}
      >
        <Card
          elevation={2}
          onClick={(e) => e.stopPropagation()}
          sx={{ position: 'absolute', ...getCardRefPosition(anchorEl) }}
        >
          <SearchInput
            searchInput={searchInput}
            searchQuery={searchQuery}
            placeholder='search (e.g. "my_dut" or "state:ready")'
            onKeyDown={(e) => {
              const goToFirstElement = () => {
                if (openCategory) {
                  openCategoryRef.current?.focus();
                } else {
                  firstElementRef.current?.focus();
                }
                e.preventDefault();
                e.stopPropagation();
              };

              if (e.key === 'Enter') {
                goToFirstElement();
                return;
              }

              keyboardUpDownHandler(
                e,
                goToFirstElement,
                () => {}, // don't do anything when going up from search bar
              );
            }}
            onChange={(e) => {
              onSearchQueryChange(e.target.value);
            }}
            key="search-input"
            style={{
              paddingTop: 8,
              marginBottom: '10px',
              position: 'sticky',
              top: 0,
              backgroundColor: colors.white,
              zIndex: 1,
            }}
          />
          <MenuList
            sx={{
              minWidth: 300,
              maxHeight: 400,
              overflow: 'auto',
              paddingTop: 0,
            }}
            onKeyDown={(e) => {
              keyboardUpDownHandler(e);
              switch (e.key) {
                case 'Delete':
                case 'Cancel':
                case 'Backspace':
                  setSearchQuery('');
                  searchInput.current?.focus();
                  break;
                case 'Escape':
                  closeMenu();
              }

              handleRandomTextInput(e);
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
            ) : filterResults.length > 0 ? (
              [
                commonFilterResults && [
                  commonFilterResults.length > 0 && (
                    <Typography
                      tabIndex={-1}
                      variant="caption"
                      color={colors.grey[700]}
                      fontStyle="italic"
                      sx={{
                        paddingLeft: '16px',
                        display: 'block',
                      }}
                      key="common_filters_title"
                    >
                      Common filters
                    </Typography>
                  ),
                  commonFilterResults?.map(renderOption),

                  otherFilterResults.length > 0 &&
                    commonFilterResults.length > 0 && (
                      <Divider
                        sx={{
                          backgroundColor: 'transparent',
                        }}
                        key="common_filters_divider"
                      />
                    ),

                  commonOptions.length > 0 && otherFilterResults.length > 0 && (
                    <Typography
                      variant="caption"
                      color={colors.grey[700]}
                      fontStyle="italic"
                      sx={{
                        margin: '16px',
                      }}
                      key="other_filters_title"
                    >
                      Other filters
                    </Typography>
                  ),
                ],
                otherFilterResults.map(renderOption),
              ]
            ) : (
              <div
                css={{
                  width: '100%',
                  height: '100%',
                  display: 'flex',
                  justifyContent: 'center',
                  alignItems: 'center',
                  padding: '16px',
                  boxSizing: 'border-box',
                  color: colors.grey[600],
                }}
              >
                No results
              </div>
            )}
          </MenuList>
        </Card>
        <div
          css={{
            position: 'absolute',
            ...getInnerCardRefPositions(anchorEl, openCategory?.anchor),
          }}
        >
          {renderOpenCategory()}
        </div>
      </div>
    </>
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

const getInnerCardRefPositions = (
  anchorEl: HTMLElement | null,
  anchorElInner: HTMLElement | undefined,
) => {
  const anchorRect = anchorEl?.getBoundingClientRect();
  const outerMenuRect = anchorElInner?.getBoundingClientRect();
  const outerMenuParentWidth =
    anchorElInner?.parentElement?.getBoundingClientRect().width;

  if (!anchorRect || !outerMenuRect || !outerMenuParentWidth) return;

  const anchorParentRect = anchorEl?.parentElement?.getBoundingClientRect();

  const newInnerCardRefPosition = {
    left: `${anchorRect.left - (anchorParentRect?.left || 0) + outerMenuParentWidth}px`,
    top: '',
    bottom: '',
  };
  if (outerMenuRect.top > window.innerHeight / 2) {
    newInnerCardRefPosition.top = '';
    newInnerCardRefPosition.bottom = `${-outerMenuRect.bottom + anchorRect.top - 30}px`;
  } else {
    newInnerCardRefPosition.top = `${outerMenuRect.top - anchorRect.top - 30}px`;
    newInnerCardRefPosition.bottom = '';
  }
  return newInnerCardRefPosition;
};
