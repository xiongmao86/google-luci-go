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

import { BLANK_VALUE } from '@/fleet/constants/filters';
import { SelectedOptions } from '@/fleet/types';


export type GetFiltersResult =
  | { filters: SelectedOptions; error: undefined }
  | { filters: undefined; error: Error };

/** The input is expected to follow AIP - 160.
 * For now it's limited to inputs following the format:
 *   'key1 = ("value1" OR "value2") key = "value" NOT key3 (NOT key4 OR key4 =...)'.
 * Nested parentheses are not supported.
 * E.g.: 'fleet_labels.pool = ("default" OR "test")'
 * TODO: Consider moving this to a shared location
 */
export const parseFilters = (
  str: string,
  filters: SelectedOptions = {},
): GetFiltersResult => {
  const trimmedStr = str.trim();
  if (trimmedStr === '') {
    return { filters, error: undefined };
  }

  // Case 1: NOT key ...
  if (trimmedStr.startsWith('NOT')) {
    const match = trimmedStr.match(/^(NOT\s+\S+)(\s.*)?$/);

    if (!match) {
      return {
        filters: undefined,
        error: Error('Invalid NOT expression, expecgted `NOT key ...`'),
      };
    }

    const key = match[1].replace(/^NOT/, '').trim();
    const rest = match[2] || '';

    return parseFilters(rest, {
      ...filters,
      [key]: [...(filters[key] ?? []), BLANK_VALUE],
    });
  }
  // Case 2: (NOT key OR ...)
  else if (trimmedStr.startsWith('(')) {
    // split the stuff inside parenthesis and the rest
    let match = trimmedStr.match(/([^()]*(?:\([^()]*\)[^()]*)?)\)(.*)$/);
    if (!match) {
      return {
        filters: undefined,
        error: Error('Missing closing parenthesis'),
      };
    }

    const [, expr, rest] = match;

    match = expr.match(/^NOT\s+(\S+)\s+OR\s+(\S+)\s*=\s*(.*)$/s);
    if (!match) {
      return {
        filters: undefined,
        error: Error(
          'Invalid parenthesized expression, expected `(NOT key OR ...)`',
        ),
      };
    }

    const [, notKey, key, rhs] = match;
    if (notKey !== key) {
      return {
        filters: undefined,
        error: Error(
          'Unsupported nested expression, expected (NOT key OR key=...)',
        ),
      };
    }

    const [values, _, error] = parseRhs(rhs);

    if (error) {
      return {
        filters: undefined,
        error: error,
      };
    }

    return parseFilters(rest, {
      ...filters,
      [key]: [BLANK_VALUE, ...(filters[key] ?? []), ...values],
    });
  }

  // Case 3: key=...
  const firstEqIdx = str.indexOf('=');
  if (firstEqIdx === -1) return { filters, error: undefined };

  const key = str.substring(0, firstEqIdx).trim();
  const rest = str.substring(firstEqIdx + 1).trim();

  const [values, rhsEndIdx, error] = parseRhs(rest);

  if (error) {
    return {
      filters: undefined,
      error: error,
    };
  }

  return parseFilters(rest.substring(rhsEndIdx + 1), {
    ...filters,
    [key]: [...(filters[key] ?? []), ...values],
  });
};

/**
 * Parses rhs part of the key1 = ("value1" OR "value2") or key = "value"
 */
const parseRhs = (str: string): [string[], number, Error | undefined] => {
  let values: string[] = [];
  let rhsEndIdx = -1;

  const trimmedStr = str.trim();
  if (trimmedStr[0] === '(') {
    rhsEndIdx = trimmedStr.indexOf(')', 1);
    if (rhsEndIdx === -1) {
      return [values, rhsEndIdx, Error('Missing closing parenthesis')];
    }

    values = trimmedStr
      .substring(1, rhsEndIdx)
      .split(/\s+OR\s+(?=(?:[^"]*(?:"(?:\\.|[^"])*"[^"]*)*)*$)/) // Find the word OR, peek ahead and check if there are an even number of quotes (skip escaped quotes).
      .map((s) => s.trim().replace(/^"/, '').replace(/"$/, ''));

    if (values.some((v) => v === '')) {
      return [values, rhsEndIdx, Error('Found a hanging ORs')];
    }
  } else if (trimmedStr[0] === '"') {
    rhsEndIdx = trimmedStr.indexOf('"', 1);
    rhsEndIdx = rhsEndIdx === -1 ? trimmedStr.length : rhsEndIdx;
    values = [trimmedStr.substring(1, rhsEndIdx)];
  } else {
    return [
      values,
      rhsEndIdx,
      Error(`Unexpected character '${trimmedStr[0]}': should be one of '("'`),
    ];
  }

  return [values, rhsEndIdx, undefined];
};

/**
 * The output is expected to follow AIP - 160.
 * For now it's limited to outputs following the format:
 *   "key1 = (value1 OR value2) key = value".
 * E.g.: "fleet_labels.pool = (default OR test)"
 * It also encloses values in quotes, as values can contain whitespaces,
 * and AIP-160 treats them as a whole.
 * More information: see the STRING description:
 * https://google.aip.dev/assets/misc/ebnf-filtering.txt
 * TODO: Consider moving this to a shared location
 */
export const stringifyFilters = (filters: SelectedOptions): string =>
  Object.entries(filters)
    .filter(([_key, values]) => values && values[0])
    .map(([key, values]) => {
      const actualValues = values.filter((v) => v !== BLANK_VALUE);
      const hasBlankFilter = values.length > actualValues.length;

      let valueFilter = '';
      if (actualValues.length === 1) {
        valueFilter = `${key} = "${actualValues[0]}"`;
      } else if (actualValues.length > 1) {
        valueFilter = `${key} = (${actualValues
          .map((v) => `"${v}"`)
          .join(' OR ')})`;
      }

      if (!hasBlankFilter) {
        return valueFilter;
      }

      if (!valueFilter) {
        return `NOT ${key}`;
      }

      return `(NOT ${key} OR ${valueFilter})`;
    })
    .join(' ');