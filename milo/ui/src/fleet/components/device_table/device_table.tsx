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

import { Alert } from '@mui/material';
import {
  GridColumnVisibilityModel,
  GridRowModel,
  GridRowSelectionModel,
  GridSortModel,
} from '@mui/x-data-grid';
import _ from 'lodash';
import { useState, useMemo, useEffect } from 'react';
import { useLocalStorage } from 'react-use';

import {
  getPageSize,
  PagerContext,
  emptyPageTokenUpdater,
  getCurrentPageIndex,
} from '@/common/components/params_pager';
import { StyledGrid } from '@/fleet/components/styled_data_grid';
import { DEFAULT_DEVICE_COLUMNS } from '@/fleet/config/device_config';
import { COLUMNS_LOCAL_STORAGE_KEY } from '@/fleet/constants/local_storage_keys';
import { COLUMNS_PARAM_KEY } from '@/fleet/constants/param_keys';
import { useOrderByParam } from '@/fleet/hooks/order_by';
import { getErrorMessage } from '@/fleet/utils/errors';
import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';
import { Device } from '@/proto/go.chromium.org/infra/fleetconsole/api/fleetconsolerpc/service.pb';

import { ColumnMenu } from './column_menu';
import { getColumns, orderColumns } from './columns';
import {
  BASE_DIMENSIONS,
  COLUMN_OVERRIDES,
  labelValuesToString,
} from './dimensions';
import { FleetToolbar, FleetToolbarProps } from './fleet_toolbar';
import { Pagination } from './pagination';
import { getVisibilityModel } from './search_param_utils';

const UNKNOWN_ROW_COUNT = -1;

// Used to get around TypeScript issues with custom toolbars.
// See: https://mui.com/x/react-data-grid/components/?srsltid=AfmBOoqlDTexbfxLLrstTWIEaJ97nrqXGVqhaMHF3Q2yIujjoMRTtTvF#custom-slot-props-with-typescript
declare module '@mui/x-data-grid' {
  interface ToolbarPropsOverrides extends FleetToolbarProps {}
}

const computeSelectedRows = (
  gridSelection: GridRowSelectionModel,
  rows: GridRowModel[],
): GridRowModel[] => {
  const selectedSet = new Set(gridSelection);
  return rows.filter((r) => selectedSet.has(r.id));
};

const getRow = (device: Device) =>
  Object.fromEntries<string>([
    ...Object.entries(BASE_DIMENSIONS).map<[string, string]>(([id, dim]) => [
      id,
      dim.getValue?.(device) ?? labelValuesToString([id]),
    ]),
    ...Object.entries(device.deviceSpec?.labels ?? {}).map<[string, string]>(
      ([label, { values }]) => [
        label,
        COLUMN_OVERRIDES[label]?.getValue?.(device) ??
          labelValuesToString(values),
      ],
    ),
  ]);

const getOrderByFromSortModel = (sortModel: GridSortModel): string => {
  if (sortModel.length !== 1) {
    return '';
  }

  const sortItem = sortModel[0];
  const sortKey = BASE_DIMENSIONS[sortItem.field]
    ? sortItem.field
    : `labels.${sortItem.field}`;
  return sortItem.sort === 'desc' ? `${sortKey} desc` : sortKey;
};

interface DeviceTableProps {
  devices: readonly Device[];
  columnIds: string[];
  nextPageToken: string;
  pagerCtx: PagerContext;
  isError: boolean;
  error: unknown;
  isLoading: boolean;
  isLoadingColumns: boolean;
  totalRowCount?: number;
}

// Saves a state and keeps it in sync with both query parameters and local storage
// The priority order for the source of truth is query parameters -> local storage -> default value
const useParamsAndLocalStorage = (
  searchParamsKey: string,
  localStorageKey: string,
  defaultValue: string[],
): [string[], React.Dispatch<React.SetStateAction<string[]>>] => {
  const [searchParams, setSearchParams] = useSyncedSearchParams();
  const [localStorage, setLocalStorage] =
    useLocalStorage<string[]>(localStorageKey);

  // We also keep an internal state, this allows us to return this to the user
  // so they can speedup their computations and not wait for
  // query parameters and local storage to update
  const [synchedState, setSynchedState] = useState(() => {
    const searchParamValues = searchParams.getAll(searchParamsKey);
    if (searchParamValues && searchParamValues.length > 0)
      return searchParamValues;

    if (localStorage && localStorage.length > 0) {
      return localStorage;
    }

    return defaultValue;
  });

  // Sets the query paramers if they are not set and only local storage is present
  useEffect(() => {
    const searchParamValues = searchParams.getAll(searchParamsKey);
    if (searchParamValues && searchParamValues.length > 0) return;

    if (localStorage && localStorage.length > 0) {
      const newSearchParams = new URLSearchParams(searchParams);
      for (const el of localStorage) {
        newSearchParams.append(COLUMNS_PARAM_KEY, el);
      }
      setSearchParams(newSearchParams);
    }
  }, [localStorage, searchParams, searchParamsKey, setSearchParams]);

  const setter = (newList: string[] | ((prev: string[]) => string[])) => {
    if (typeof newList === 'function') newList = newList(synchedState);
    setSynchedState(newList);

    const newSearchParams = new URLSearchParams(searchParams);
    newSearchParams.delete(searchParamsKey);

    if (_.isEqual(_.sortBy(newList), _.sortBy(defaultValue))) {
      setLocalStorage(undefined);
      setSearchParams(newSearchParams);
    } else {
      for (const el of newList) {
        newSearchParams.append(COLUMNS_PARAM_KEY, el);
      }
      setSearchParams(newSearchParams);
      setLocalStorage(newList);
    }
  };

  return [synchedState, setter];
};

export function DeviceTable({
  devices,
  columnIds,
  nextPageToken,
  pagerCtx,
  isError,
  error,
  isLoading,
  isLoadingColumns,
  totalRowCount,
}: DeviceTableProps) {
  const [searchParams, setSearchParams] = useSyncedSearchParams();
  const [sortModel, setSortModel] = useState<GridSortModel>([]);
  const [, setOrderByParam] = useOrderByParam();

  const [visibleColumns, setVisibleColumns] = useParamsAndLocalStorage(
    COLUMNS_PARAM_KEY,
    COLUMNS_LOCAL_STORAGE_KEY,
    DEFAULT_DEVICE_COLUMNS,
  );

  // See: https://mui.com/x/react-data-grid/row-selection/#controlled-row-selection
  const [rowSelectionModel, setRowSelectionModel] =
    useState<GridRowSelectionModel>([]);

  const rows = devices.map(getRow);

  const onSortModelChange = (newSortModel: GridSortModel) => {
    // Update order by param and clear pagination token when the sort model changes.
    setSortModel(newSortModel);
    setOrderByParam(getOrderByFromSortModel(newSortModel));
    setSearchParams(emptyPageTokenUpdater(pagerCtx));
  };

  const columns = useMemo(() => {
    return orderColumns(getColumns(columnIds), visibleColumns);
  }, [columnIds, visibleColumns]);

  const onColumnVisibilityModelChange = (
    newColumnVisibilityModel: GridColumnVisibilityModel,
  ) => {
    setVisibleColumns(
      Object.entries(newColumnVisibilityModel)
        .filter(([_key, val]) => val)
        .map(([key, _val]) => key),
    );
  };

  if (isError)
    return (
      <Alert severity="error">
        Something went wrong: {getErrorMessage(error, 'list devices')}
      </Alert>
    );

  return (
    <StyledGrid
      slots={{
        pagination: Pagination,
        columnMenu: ColumnMenu,
        toolbar: FleetToolbar,
      }}
      slotProps={{
        pagination: {
          pagerCtx: pagerCtx,
          nextPageToken: nextPageToken,
          totalRowCount: totalRowCount,
        },
        toolbar: {
          selectedRows: computeSelectedRows(rowSelectionModel, rows),
          isLoadingColumns: isLoadingColumns,
        },
      }}
      disableRowSelectionOnClick
      checkboxSelection
      onRowSelectionModelChange={(newRowSelectionModel) => {
        setRowSelectionModel(newRowSelectionModel);
      }}
      rowSelectionModel={rowSelectionModel}
      sortModel={sortModel}
      onSortModelChange={onSortModelChange}
      rowCount={UNKNOWN_ROW_COUNT}
      sortingMode="server"
      paginationMode="server"
      pageSizeOptions={pagerCtx.options.pageSizeOptions}
      paginationModel={{
        page: getCurrentPageIndex(pagerCtx),
        pageSize: getPageSize(pagerCtx, searchParams),
      }}
      columnVisibilityModel={getVisibilityModel(columnIds, visibleColumns)}
      onColumnVisibilityModelChange={onColumnVisibilityModelChange}
      rows={rows}
      columns={columns}
      loading={isLoading}
    />
  );
}
