import { Card, MenuList } from '@mui/material';
import { useCallback, useEffect, useState } from 'react';

import { fuzzySort, fuzzySubstring } from '@/fleet/utils/fuzzy_sort';

import { OptionsMenu } from '../filter_dropdown/options_menu';
import { Footer } from '../options_dropdown/footer';

import { makeMlOption, SharedSubOptionsProps } from '.';

const Component = ({
  searchQuery,
  clearQuery,
  closeMenu,
  closeInnerMenu,
  componentProps: { options, applyOptions, selectedOptions },
}: SharedSubOptionsProps & {
  componentProps: {
    options: { label: string; value: string }[];
    applyOptions: (options: Set<string>) => void;
    selectedOptions: Set<string>;
  };
}) => {
  const [tempSelectedOptions, setTempSelectedOptions] =
    useState(selectedOptions);

  const clearSelections = useCallback(() => {
    setTempSelectedOptions(selectedOptions);
  }, [setTempSelectedOptions, options]);

  useEffect(() => () => clearSelections(), [clearSelections]);

  useEffect(() => {
    clearSelections();
  }, [options]);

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
            applyOptions(tempSelectedOptions);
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
            applyOptions(tempSelectedOptions);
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
  applyOptions,
  selectedOptions,
}: {
  label: string;
  value: string;
  options: { label: string; value: string }[];
  selectedOptions: Set<string>;
  applyOptions: (options: Set<string>) => void;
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
      selectedOptions,
      applyOptions,
    },
  });
