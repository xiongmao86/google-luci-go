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
  MenuItem,
  MenuList,
  Skeleton,
} from '@mui/material';
import _ from 'lodash';
import { useCallback, useEffect, useRef, useState } from 'react';

import { SortedElement } from '@/fleet/utils/fuzzy_sort';

import { hasAnyModifier, keyboardUpDownHandler } from '../../utils';
import { HighlightCharacter } from '../highlight_character';
import { Footer } from '../options_dropdown/footer';
import { SearchInput } from '../search_input';

export type OptionComponentProps<T> = {
  searchQuery: string;
  optionComponentProps: T;
};

export type OptionComponent<T> = React.FC<OptionComponentProps<T>>;

export type FilterCategoryData<T> = {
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
  filterOptions: FilterCategoryData<T>[];
  onApply: () => void;
  anchorEl: HTMLElement | null;
  setAnchorEL: React.Dispatch<React.SetStateAction<HTMLElement | null>>;
  isLoading?: boolean;
}

// TODO: b/406242608 Cover this with tests. We could probably split the device_list_filter_bar tests to be shared for this component
export function FilterDropdown<T>({
  filterOptions,
  onApply,
  anchorEl,
  setAnchorEL,
  isLoading,
}: FilterDropdownProps<T>) {
  const [openCategory, setOpenCategory] = useState<
    { value: string } | undefined
  >();
  const [searchQuery, setSearchQuery] = useState('');
  const searchInput = useRef<HTMLInputElement>(null);

  const listElRefs = useRef<Record<string, HTMLElement | null>>({});

  useEffect(() => {
    // The autofocus prop is not working
    // https://github.com/mui/material-ui/issues/40397
    if (anchorEl) {
      searchInput.current?.focus();
    }
  }, [anchorEl]);

  const closeInnerMenu = useCallback(() => {
    openCategory?.value && listElRefs.current?.[openCategory?.value]?.focus();
    setOpenCategory(undefined);
  }, [openCategory]);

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
      } as SortedElement<FilterCategoryData<T>>;
    })
    .filter((a) => searchQuery === '' || a.score > 0)
    .sort((a, b) => b.score - a.score);

  // Need to keep this in a ref so that the debounced function
  // can get the latest updated value
  const firstFilterResult = useRef<string>();
  useEffect(() => {
    firstFilterResult.current = filterResults.at(0)?.el.value;
  }, [filterResults]);

  // eslint-disable-next-line react-hooks/exhaustive-deps
  const debouncedOpenFirst = useCallback(
    _.debounce(() => {
      if (firstFilterResult.current) {
        setOpenCategory({ value: firstFilterResult.current });
      }
    }, 200),
    [setOpenCategory],
  );

  const handleRandomTextInput: (e: React.KeyboardEvent<HTMLElement>) => void = (
    e: React.KeyboardEvent<HTMLElement>,
  ) => {
    // allow user to search when any alphanumeric key has been pressed
    if (/^[a-zA-Z0-9]\b/.test(e.key) && !hasAnyModifier(e)) {
      searchInput.current?.focus();
      setSearchQuery((old) => old + e.key);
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
            switch (e.key) {
              case 'Tab':
                closeMenu();
                break;

              case 'Escape':
              case 'ArrowLeft':
                closeInnerMenu();
                break;

              case e.ctrlKey && 'Enter':
                applyOptions();
                break;

              case 'Delete':
              case 'Backspace':
              case 'Cancel':
                setSearchQuery('');
                searchInput.current?.focus();
                break;
            }

            handleRandomTextInput(e);
          }}
        >
          <OptionComponent
            key={openCategoryData.value}
            searchQuery={searchQuery}
            optionComponentProps={openCategoryData.optionsComponentProps}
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
          <MenuList
            sx={{
              minWidth: 200,
              maxHeight: 300,
              overflow: 'auto',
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
                  break;
              }

              handleRandomTextInput(e);
            }}
          >
            <SearchInput
              searchInput={searchInput}
              searchQuery={searchQuery}
              onChange={(e) => {
                setSearchQuery(e.currentTarget.value);
              }}
              key="search-input"
              onKeyDown={(e) => {
                switch (e.key) {
                  case 'Enter': {
                    // TODO: fix this horrible hack
                    dispatchKeysWithDelay([
                      { key: 'ArrowDown', code: 'ArrowDown' },
                      { key: 'ArrowDown', code: 'ArrowDown' },
                      { key: 'ArrowDown', code: 'ArrowDown' },
                      { key: 'ArrowRight', code: 'ArrowRight' },
                      { key: ' ', code: 'Space' },
                      { key: 'Enter', code: 'Enter', ctrlKey: true },
                    ]);
                    break;
                  }
                  case e.ctrlKey && 'j':
                  case 'ArrowDown':
                    firstFilterResult.current &&
                      listElRefs.current?.[firstFilterResult.current]?.focus();
                    e.stopPropagation();
                    e.preventDefault();
                }
                if (
                  /^[a-zA-Z0-9]\b/.test(e.key) &&
                  !hasAnyModifier(e) &&
                  !openCategory?.value
                ) {
                  debouncedOpenFirst();
                }
              }}
            />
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
              [
                filterResults.map((searchResult) => {
                  const parent = searchResult;
                  const parentMatches = parent.matches;

                  return (
                    <MenuItem
                      onClick={() => {
                        // The onClick fires also when closing the menu
                        if (openCategory?.value !== parent.el.value) {
                          setOpenCategory({
                            value: parent.el.value,
                          });
                        } else {
                          setOpenCategory(undefined);
                        }
                      }}
                      ref={(ref) => (listElRefs.current[parent.el.value] = ref)}
                      onKeyDown={(e) => {
                        if (
                          e.key === 'ArrowRight' ||
                          (e.key === 'l' && e.ctrlKey)
                        ) {
                          e.currentTarget.click();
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
                      <HighlightCharacter
                        variant="body2"
                        highlightIndexes={parentMatches}
                      >
                        {parent.el.label}
                      </HighlightCharacter>
                      <ArrowRightIcon />
                    </MenuItem>
                  );
                }),
              ]
            )}
          </MenuList>
        </Card>
        <div
          css={{
            position: 'absolute',
            ...getInnerCardRefPositions(
              anchorEl,

              openCategory?.value
                ? (listElRefs.current?.[openCategory.value] ?? undefined)
                : undefined,
            ),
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

  if (!anchorRect) return;
  if (!outerMenuRect) return;

  const anchorParentRect = anchorEl?.parentElement?.getBoundingClientRect();

  const newInnerCardRefPosition = {
    left: `${anchorRect.left - (anchorParentRect?.left || 0) + outerMenuRect.width + 15}px`,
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

function sleep(ms: number) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

// Async function to dispatch events sequentially with delay
async function dispatchKeysWithDelay(
  keySequence: { key: string; code: string; ctrlKey?: boolean }[],
) {
  for (let i = 0; i < keySequence.length; i++) {
    const keyInfo = keySequence[i];
    const event = new KeyboardEvent('keydown', {
      ...keyInfo,
      bubbles: true,
      cancelable: true,
    });

    document.activeElement?.dispatchEvent(event);

    if (i < keySequence.length - 1) {
      // This yield the execution so that react can run updates
      await sleep(0);
    }
  }
}
