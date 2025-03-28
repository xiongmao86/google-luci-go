// Copyright 2023 The LUCI Authors.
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

import { GridColumnVisibilityModel } from '@mui/x-data-grid';

import { COLUMNS_PARAM_KEY } from '@/fleet/constants/param_keys';

const areVisibilityModelsEqual = (
  a: GridColumnVisibilityModel,
  b: string[],
) => {
  const keys = Object.keys(a);
  return keys.every((key) => !!a[key] === b.includes(key));
};

export function getVisibleColumns(
  params: URLSearchParams,
  defaultColumn: string[],
  visibileColumnsLocalStorage: string[] | undefined,
): string[] {
  const paramsColumns = params.getAll(COLUMNS_PARAM_KEY);
  if (paramsColumns.length !== 0) return paramsColumns;

  if (visibileColumnsLocalStorage && visibileColumnsLocalStorage.length > 0)
    return visibileColumnsLocalStorage;

  return defaultColumn;
}

export function getVisibilityModel(
  allColumns: string[],
  visibileColums: string[],
): GridColumnVisibilityModel {
  return allColumns.reduce(
    (acc, val) => ({
      ...acc,
      [val]: visibileColums.includes(val),
    }),
    {},
  );
}

export function visibleColumnsUpdater(
  newColumnVisibilityModel: GridColumnVisibilityModel,
  defaultColumns: string[],
) {
  return (params: URLSearchParams) => {
    const searchParams = new URLSearchParams(params);
    if (areVisibilityModelsEqual(newColumnVisibilityModel, defaultColumns)) {
      searchParams.delete(COLUMNS_PARAM_KEY);
    } else {
      Object.entries(newColumnVisibilityModel).forEach(
        ([column, isVisible]) => {
          if (isVisible && !searchParams.has(COLUMNS_PARAM_KEY, column)) {
            searchParams.append(COLUMNS_PARAM_KEY, column);
          } else if (
            !isVisible &&
            searchParams.has(COLUMNS_PARAM_KEY, column)
          ) {
            searchParams.delete(COLUMNS_PARAM_KEY, column);
          }
        },
      );
    }
    return searchParams;
  };
}
