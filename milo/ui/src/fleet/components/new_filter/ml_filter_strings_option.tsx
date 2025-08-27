import { Card, MenuList } from '@mui/material';
import { useMemo, useState } from 'react';
import * as v from 'valibot';

import { fuzzySort, fuzzySubstring } from '@/fleet/utils/fuzzy_sort';

import { OptionsMenu } from '../filter_dropdown/options_menu';
import { Footer } from '../options_dropdown/footer';

import { useFilters } from './use_filters';

import { makeMlOption, SharedSubOptionsProps } from '.';

const Component = ({
  searchQuery,
  clearQuery,
  closeMenu,
  closeInnerMenu,
  value,
  componentProps: { options, onApplyOptions },
}: SharedSubOptionsProps & {
  componentProps: {
    options: { label: string; value: string }[];
    onApplyOptions?: (options: Set<string>) => void;
  };
}) => {
  const [filters, setFilters] = useFilters(
    v.fallback(
      v.looseObject({
        [value]: v.fallback(v.set(v.string()), new Set<string>()),
      }),
      {
        [value]: new Set<string>(),
      },
    ),
  );

  const selectedOptions = useMemo(
    () => (filters.success ? filters.output[value] : new Set<string>()),
    [filters.output, filters.success, value],
  );

  const [tempSelectedOptions, setTempSelectedOptions] =
    useState(selectedOptions);

  const applyOptions = () => {
    setFilters((old) => ({
      ...old,
      [value]: tempSelectedOptions,
    }));
    onApplyOptions?.(tempSelectedOptions);
  };

  // const clearSelections = useCallback(() => {
  //   setTempSelectedOptions(selectedOptions);
  // }, [selectedOptions]);
  //
  // useEffect(() => () => clearSelections(), [clearSelections]);

  const flipOption = (value: string) => {
    tempSelectedOptions.delete(value) || tempSelectedOptions.add(value);
    setTempSelectedOptions(new Set(tempSelectedOptions));
  };

  const fuzzySorted = fuzzySort(searchQuery)(options, (o) => o.label);

  return (
    <Card onClick={(e) => e.stopPropagation()}>
      <div
        onKeyDown={(e: React.KeyboardEvent<HTMLDivElement>) => {
          if (e.key === 'Tab') {
            closeMenu();
          }
          if (e.key === 'Escape' || e.key === 'ArrowLeft') {
            closeInnerMenu();
          }
          if (e.key === 'Enter' && e.ctrlKey) {
            applyOptions();
          }
          if (
            e.key === 'Delete' ||
            e.key === 'Backspace' ||
            e.key === 'Cancel'
          ) {
            clearQuery();
          }

          // TODO handleRandomTextInput(e);
        }}
      >
        <MenuList
          variant="selectedMenu"
          sx={{
            maxHeight: 400,
            width: 300,
          }}
        >
          <OptionsMenu
            elements={fuzzySorted}
            selectedElements={tempSelectedOptions}
            flipOption={flipOption}
          />
        </MenuList>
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

export const MLFilterStringsOption = ({
  label,
  value,
  options,
  onApplyOptions,
}: {
  label: string;
  value: string;
  options: { label: string; value: string }[];
  onApplyOptions?: (options: Set<string>) => void;
}) =>
  makeMlOption({
    label,
    value,
    getSearchScore: (searchQuery: string) => {
      const sortedChildren = fuzzySort(searchQuery)(options, (o) => o.label);
      const [parentScore, parentMatches] = fuzzySubstring(searchQuery, label);
      return {
        score: Math.max(sortedChildren[0].score, parentScore),
        matches: parentMatches,
      };
    },
    component: Component,
    componentProps: {
      // TODO can this maybe be added automatically?
      options,
      onApplyOptions,
    },
  });
