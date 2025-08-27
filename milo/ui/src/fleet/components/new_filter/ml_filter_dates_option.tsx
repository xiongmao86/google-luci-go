import { MenuList } from '@mui/material';
import * as v from 'valibot';

import { DateFilter } from '@/fleet/pages/resource_request_insights_page/date_filter';
import { DateFilterData } from '@/fleet/pages/resource_request_insights_page/use_rri_filters';
import { fuzzySort, fuzzySubstring } from '@/fleet/utils/fuzzy_sort';

import { dateFilterDataParser, useFilters } from './use_filters';

import { makeMlOption, SharedSubOptionsProps } from '.';

const Component = ({
  searchQuery,
  clearQuery,
  closeMenu,
  closeInnerMenu,
  value,
  componentProps: { onApplyOptions },
}: SharedSubOptionsProps & {
  componentProps: {
    onApplyOptions?: (x: DateFilterData | undefined) => void;
  };
}) => {
  const [filters, setFilters] = useFilters(
    v.looseObject({
      [value]: v.optional(dateFilterDataParser),
    }),
  );

  return (
    <div
      onKeyDown={(e: React.KeyboardEvent<HTMLDivElement>) => {
        if (e.key === 'Tab') {
          closeMenu();
        }
        if (e.key === 'Escape' || e.key === 'ArrowLeft') {
          closeInnerMenu();
        }
        if (e.key === 'Enter' && e.ctrlKey) {
          // TOOD applyOptions(tempSelectedOptions);
        }
        if (e.key === 'Delete' || e.key === 'Backspace' || e.key === 'Cancel') {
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
        <DateFilter
          searchQuery={searchQuery}
          optionComponentProps={{
            onFiltersChange: (x) => {
              setFilters((old) => ({
                ...old,
                option2: x.qa_actual_delivery_date,
              }));
              onApplyOptions?.(x.qa_actual_delivery_date);
            },
            onClose: closeInnerMenu,
            filters: {
              qa_actual_delivery_date: filters.success
                ? filters.output[value]
                : undefined,
            },
            option: {
              value: 'qa_actual_delivery_date',
              getChildrenSearchScore: () => 5, // Not used
              optionsComponent: () => <></>, // Not used
            },
            onApply: () => {}, // Not used
          }}
        />
      </MenuList>
    </div>
  );
};

export const MLFilterDatesOption = ({
  label,
  value,
  options,
  onApplyOptions,
  filters,
}: {
  label: string;
  value: string;
  options: { label: string; value: string }[];
  onApplyOptions?: (x: DateFilterData | undefined) => void;
  filters: DateFilterData | undefined;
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
      onApplyOptions,
      filters,
    },
  });
