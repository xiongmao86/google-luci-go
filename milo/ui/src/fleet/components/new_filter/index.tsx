import AddIcon from '@mui/icons-material/Add';
import {
  Backdrop,
  Box,
  Card,
  Chip,
  Divider,
  MenuItem,
  MenuList,
  Skeleton,
  Typography,
} from '@mui/material';
import { ArrowRightIcon } from '@mui/x-date-pickers';
import { useCallback, useEffect, useRef, useState } from 'react';

import { colors } from '@/fleet/theme/colors';
import { hasAnyModifier, keyboardUpDownHandler } from '@/fleet/utils';

import {
  getCardRefPosition,
  getInnerCardRefPositions,
} from '../filter_dropdown/filter_dropdown';
import { HighlightCharacter } from '../highlight_character';
import { SearchInput } from '../search_input';

export type SharedSubOptionsProps = {
  searchQuery: string;
  clearQuery: () => void;
  closeMenu: () => void;
  closeInnerMenu: () => void;
  value: string;
  label: string;
};

export type InnerMLOption<T> = {
  value: string;
  label: string;
  getSearchScore: (searchQuery: string) => {
    score: number;
    matches: number[];
  };

  component: React.FC<
    SharedSubOptionsProps & {
      componentProps: T;
    }
  >;
  componentProps: T;
};

export type MLOption = <R>(cont: <T>(subOption: InnerMLOption<T>) => R) => R;

export function makeMlOption<T>(a: InnerMLOption<T>): MLOption {
  return <R,>(cont: (a: InnerMLOption<T>) => R) => cont(a);
}

export type MLFilterProps = {
  options: MLOption[];
  isLoading: boolean;
  commonOptions?: string[];
};
export const MLFilter = ({
  isLoading,
  options,
  commonOptions,
}: MLFilterProps) => {
  const [anchorEl, setAnchorEL] = useState<HTMLElement | null>(null);

  const [openCategory, setOpenCategory] = useState<
    { value: string; anchor: HTMLElement } | undefined
  >();
  const [searchQuery, setSearchQuery] = useState('');
  const searchInput = useRef<HTMLInputElement>(null);

  useEffect(() => {
    // The autofocus prop is not working
    // https://github.com/mui/material-ui/issues/40397
    if (anchorEl) {
      searchInput.current?.focus();
    }
  }, [anchorEl]);

  const closeInnerMenu = useCallback(() => {
    openCategory?.anchor?.focus();
    setOpenCategory(undefined);
  }, [openCategory]);

  const closeMenu = () => {
    setSearchQuery('');
    closeInnerMenu();
    setAnchorEL(null);
  };

  const filterResults = options
    .map((cont) =>
      cont((option) => {
        const searchScore = option.getSearchScore(searchQuery);

        return {
          // el: option,
          el: {
            label: option.label,
            value: option.value,
          },
          score: searchScore.score,
          matches: searchScore.matches,
        }; // as SortedElement<FilterCategoryData<T>>;
      }),
    )
    .filter((a) => searchQuery === '' || a.score > 0)
    .sort((a, b) => b.score - a.score);

  const otherFilterResults = commonOptions
    ? filterResults.filter((option) => !commonOptions.includes(option.el.value))
    : filterResults;

  const commonFilterResults =
    commonOptions &&
    filterResults?.filter((option) => commonOptions.includes(option.el.value));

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

  const renderOption = (searchResult: (typeof filterResults)[number]) => {
    const parent = searchResult;
    const parentMatches = parent.matches;

    return (
      <MenuItem
        onClick={(event) => {
          // The onClick fires also when closing the menu
          if (openCategory?.value !== parent.el.value) {
            console.log(
              'Opening sub menu',

              parent.el.value,
            );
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
        <HighlightCharacter variant="body2" highlightIndexes={parentMatches}>
          {parent.el.label}
        </HighlightCharacter>
        <ArrowRightIcon />
      </MenuItem>
    );
  };

  const renderOpenCategory = () => {
    if (!openCategory) return <></>;

    const openOptionComponentCont = options.find((cont) =>
      cont((o) => o.value === openCategory.value),
    );
    if (!openOptionComponentCont) return <></>;

    return openOptionComponentCont((openOption) => {
      const OptionComponent = openOption.component;

      return (
        <OptionComponent
          componentProps={openOption.componentProps}
          searchQuery={searchQuery}
          clearQuery={() => {
            setSearchQuery('');
          }}
          closeMenu={closeMenu}
          closeInnerMenu={closeInnerMenu}
          label={openOption.label}
          value={openOption.value}
        />
      );
    });
  };

  return (
    <>
      <Chip
        onClick={(event) => setAnchorEL(event.currentTarget)}
        label="Add filter"
        variant="outlined"
        icon={<AddIcon sx={{ color: colors.blue[600], width: 18 }} />}
      ></Chip>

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
            <SearchInput
              searchInput={searchInput}
              searchQuery={searchQuery}
              onChange={(e) => {
                setSearchQuery(e.currentTarget.value);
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

                  otherFilterResults.length > 0 && (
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
};
