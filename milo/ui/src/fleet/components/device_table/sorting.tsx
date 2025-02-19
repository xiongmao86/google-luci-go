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

import { GridSortModel } from '@mui/x-data-grid';
import { useCallback, useMemo, useState } from 'react';

import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';

import { BASE_DIMENSIONS } from './columns';

const ORDER_BY_PARAM_KEY = 'order_by';

const getOrderByFromSortModel = (sortModel: GridSortModel): string => {
  if (sortModel.length !== 1) {
    return '';
  }

  const sortItem = sortModel[0];
  const baseDimension = BASE_DIMENSIONS.filter(
    (dim) => dim.id === sortItem.field,
  )[0];
  const sortKey = baseDimension ? baseDimension.id : `labels.${sortItem.field}`;
  return sortItem.sort === 'desc' ? `${sortKey} desc` : sortKey;
};

export function useOrderByParam(
  pageTokenKey: string,
): [string, (value: string) => void] {
  const [searchParams, setSearchParams] = useSyncedSearchParams();
  const orderByParam = useMemo(
    () => searchParams.get(ORDER_BY_PARAM_KEY) ?? '',
    [searchParams],
  );

  const updateOrderByParam = useCallback(
    (newOrderBy: string) => {
      const newSearchParams = new URLSearchParams(searchParams);
      if (newOrderBy === '') {
        newSearchParams.delete(ORDER_BY_PARAM_KEY);
      } else {
        newSearchParams.set(ORDER_BY_PARAM_KEY, newOrderBy);
      }

      // Clear out all the page tokens when the ordering changes.
      // An AIP-158 page token is only valid for the option that generated it.
      newSearchParams.delete(pageTokenKey);

      setSearchParams(newSearchParams);
    },
    [searchParams, setSearchParams],
  );

  return [orderByParam, updateOrderByParam];
}

export function useSortModel(
  setOrderByParam: (value: string) => void,
): [GridSortModel, (sortModel: GridSortModel) => void] {
  const [sortModel, setSortModel] = useState<GridSortModel>([]);

  const updateSortModel = useCallback(
    (newSortModel: GridSortModel) => {
      setSortModel(newSortModel);
      setOrderByParam(getOrderByFromSortModel(newSortModel));
    },
    [setSortModel, setOrderByParam],
  );

  return [sortModel, updateSortModel];
}
