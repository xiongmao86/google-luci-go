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

import { GridPaginationModel } from '@mui/x-data-grid';
import { useState } from 'react';

import { ParamsPagerProps } from '@/common/components/params_pager';
import {
  emptyPageTokenUpdater,
  getPageSize,
  getPrevPageToken,
  getState,
  handleNextPage,
  handlePrevPage,
  pageSizeUpdater,
  pageTokenUpdater,
} from '@/common/components/params_pager/context';
import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';

export function usePaginationModel({
  pagerCtx,
  nextPageToken,
}: ParamsPagerProps): [
  GridPaginationModel,
  (model: GridPaginationModel) => void,
] {
  const [searchParams, setSearchParams] = useSyncedSearchParams();
  const [paginationModel, setPaginationModel] = useState<GridPaginationModel>({
    page: getState(pagerCtx).prevTokens.length,
    pageSize: getPageSize(pagerCtx, searchParams),
  });

  const handlePaginationModelChange = (
    newPaginationModel: GridPaginationModel,
  ) => {
    const isPageSizeChanged =
      newPaginationModel.pageSize !== paginationModel.pageSize;
    const isPrevPage = newPaginationModel.page < paginationModel.page;
    const isNextPage = newPaginationModel.page > paginationModel.page;

    if (isPageSizeChanged) {
      setSearchParams(pageSizeUpdater(pagerCtx, newPaginationModel.pageSize));
      // Move to the first page.
      newPaginationModel.page = 0;
      setSearchParams(emptyPageTokenUpdater(pagerCtx));
    } else if (isPrevPage) {
      setSearchParams(pageTokenUpdater(pagerCtx, getPrevPageToken(pagerCtx)));
      handlePrevPage(pagerCtx);
    } else if (isNextPage) {
      handleNextPage(pagerCtx, searchParams);
      setSearchParams(pageTokenUpdater(pagerCtx, nextPageToken));
    }

    setPaginationModel(newPaginationModel);
  };

  return [paginationModel, handlePaginationModelChange];
}
