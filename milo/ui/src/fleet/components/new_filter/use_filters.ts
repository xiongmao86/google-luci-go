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

import { useCallback, useMemo } from 'react';
import { stringify, parse } from 'superjson';
import * as v from 'valibot';

import {
  DateFilterData,
  RangeFilterData,
} from '@/fleet/pages/resource_request_insights_page/use_rri_filters';
import { toIsoString } from '@/fleet/utils/dates';
import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';

export function useFilters<T extends v.GenericSchema>(filterValidator: T) {
  const [searchParams, setSearchParams] = useSyncedSearchParams();

  const filters = useMemo(() => {
    // TODO: handle legacy filters
    return v.safeParse(
      filterValidator,
      parse(searchParams.get('filters') || '{}'),
    );
  }, [filterValidator, searchParams]);

  const setFilters = useCallback(
    (
      newFilters:
        | v.InferInput<T>
        | ((oldFilters: v.InferInput<T>) => v.InferInput<T>),
    ) => {
      if (typeof newFilters === 'function')
        // @ts-expect-error: v.InferInput<T> could also be a function but with different arguments so this check is not technically
        //  exaustive. That being said this limitation is also shared by reacts useState so this implementation is good enough
        //  https://react.dev/reference/react/useState#im-trying-to-set-state-to-a-function-but-it-gets-called-instead
        newFilters = newFilters(filters.success ? filters.output : undefined);

      searchParams.set('filters', stringify(newFilters));
      setSearchParams(searchParams);
    },
    [filters, searchParams, setSearchParams],
  );

  return [filters, setFilters] as const;
}

const stringArrayToAIP = (key: string, values: string[]) =>
  values.length > 1
    ? `${key} = (${values.map((v) => `"${v}"`).join(' OR ')})`
    : `${key} = "${values[0]}"`;

const stringSetToAIP = (key: string, values: Set<string>) => {
  if (values.size === 0) return '';
  if (values.size === 1) return `${key} = "${values.values().next().value}"`;

  return `${key} = (${[...values].map((v) => `"${v}"`).join(' OR ')})`;
};

const dateFilterToAIP = (key: string, values: DateFilterData) => {
  const parts = [];
  if (values.min) {
    parts.push(`${key}_min >= ${toIsoString(values.min)}`);
  }
  if (values.max) {
    parts.push(`${key}_max <= ${toIsoString(values.max)}`);
  }
  return parts.join(' AND ');
};

export const dateFilterDataParser = v.object({
  min: v.optional(
    v.object({
      year: v.number(),
      month: v.number(),
      day: v.number(),
    }),
  ),
  max: v.optional(
    v.object({
      year: v.number(),
      month: v.number(),
      day: v.number(),
    }),
  ),
});

const rangeFilterToAIP = (key: string, values: RangeFilterData) => {
  const parts = [];
  if (values.min) {
    parts.push(`${key}_min >= ${values.min}`);
  }
  if (values.max) {
    parts.push(`${key}_max <= ${values.max}`);
  }
  return parts.join(' AND ');
};

// Caution: there is no actual type checking to ensure that the type validator actually corresponds to the input type of the stringifier
//  function so double check that it is correct
const filterStringify = [
  {
    type: v.array(v.string()),
    stringifier: stringArrayToAIP,
  },
  {
    type: v.set(v.string()),
    stringifier: stringSetToAIP,
  },
  {
    type: dateFilterDataParser,
    stringifier: dateFilterToAIP,
  },
  {
    type: v.object({
      min: v.optional(v.number()),
      max: v.optional(v.number()),
    }),
    stringifier: rangeFilterToAIP,
  },
];

// The output is expected to follow AIP - 160.
export const stringifyFilters = (
  filters: Record<
    string,
    v.InferOutput<(typeof filterStringify)[number]['type']> | undefined
  >,
): string =>
  Object.entries(filters)
    .map(([key, values]) => {
      for (const { type, stringifier } of filterStringify) {
        if (v.is(type, values)) {
          // we just checked the type so we trust it to be correct
          // eslint-disable-next-line @typescript-eslint/no-explicit-any
          return stringifier(key, values as any);
        }
      }
      // type not supported
      return '';
    })
    .filter((s) => s) // filter out '' filters
    .join(' ');
