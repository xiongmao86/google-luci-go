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

import { GridSortModel } from '@mui/x-data-grid';
import {
  screen,
  render,
  fireEvent,
  act,
  // within,
  // waitFor,
} from '@testing-library/react';
import { useState } from 'react';

import {
  getCurrentPageIndex,
  getPageSize,
  getPageToken,
  usePagerContext,
} from '@/common/components/params_pager';
import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';
import { FakeContextProvider } from '@/testing_tools/fakes/fake_context_provider';

import { DataTable } from './data_table';
import { generateColDefs } from './utils';

// jest.mock('@mui/x-data-grid', () => ({
//   useGridApiRef: () => ({
//     current: {
//       autosizeColumns: jest.fn(),
//     },
//   }),
// }));

const COLUMNS = generateColDefs({
  id: 'id',
  first_name: 'First Name',
  last_name: 'Last Name',
});

const MOCK_ROWS: { [key: string]: number | string }[] = [
  { id: 1, first_name: 'Alice', last_name: 'Smith' },
  { id: 2, first_name: 'Bob', last_name: 'Johnson' },
  { id: 3, first_name: 'Charlie', last_name: 'Williams' },
  { id: 4, first_name: 'David', last_name: 'Brown' },
  { id: 5, first_name: 'Emily', last_name: 'Jones' },
  { id: 6, first_name: 'Frank', last_name: 'Miller' },
  { id: 7, first_name: 'Grace', last_name: 'Davis' },
  { id: 8, first_name: 'Henry', last_name: 'Garcia' },
  { id: 9, first_name: 'Isabella', last_name: 'Rodriguez' },
  { id: 10, first_name: 'Jack', last_name: 'Wilson' },
  { id: 11, first_name: 'Katie', last_name: 'Martinez' },
  { id: 12, first_name: 'Liam', last_name: 'Anderson' },
  { id: 13, first_name: 'Mia', last_name: 'Taylor' },
];

function TestComponent() {
  const pagerCtx = usePagerContext({
    pageSizeOptions: [5, 10, 15],
    defaultPageSize: 5,
  });

  const totalRowCount = MOCK_ROWS.length;

  const [searchParams] = useSyncedSearchParams();
  const pageToken = getPageToken(pagerCtx, searchParams);
  const pageSize = getPageSize(pagerCtx, searchParams);
  const currentPageIndex = getCurrentPageIndex(pagerCtx);
  const [sortModel, setSortModel] = useState<GridSortModel>([]);

  // Consider pageToken is simply page's first element index in MOCK_ROWS
  const currentIndex = Number(pageToken);
  const currentRows = MOCK_ROWS.slice(currentIndex, currentIndex + pageSize);
  const currentRowCount = pageSize * currentPageIndex + currentRows.length;
  const nextPageToken =
    currentRowCount < totalRowCount ? String(currentRowCount) : '';
  return (
    <DataTable
      columns={COLUMNS}
      rows={currentRows}
      nextPageToken={nextPageToken}
      isLoading={false}
      pagerCtx={pagerCtx}
      sortModel={sortModel}
      onSortModelChange={setSortModel}
    />
  );
}

const getNthRow = async (index: number) => {
  return (await screen.findAllByRole('row')).find(
    (row) => row.getAttribute('data-rowindex') === String(index),
  );
};

const getNextPageButton = async () => {
  return await screen.findByLabelText('Go to next page');
};

const getPrevPageButton = async () => {
  return await screen.findByLabelText('Go to previous page');
};

const goToNextPage = async () => {
  await act(async () => fireEvent.click(await getNextPageButton()));
};

const goToPrevPage = async () => {
  await act(async () => fireEvent.click(await getPrevPageButton()));
};

const changePageSize = async (size: number) => {
  await act(async () =>
    fireEvent.mouseDown(await screen.findByLabelText('Rows per page:')),
  );

  const new_size_option = (await screen.findAllByRole('option')).find(
    (option) => option.getAttribute('data-value') === String(size),
  )!;
  await act(async () => fireEvent.click(new_size_option));
};

describe('<DataTable />', () => {
  it('should reflect page size change properly', async () => {
    render(
      <FakeContextProvider>
        <TestComponent />
      </FakeContextProvider>,
    );

    expect(await getNthRow(0)).toHaveAttribute('data-id', '1');
    expect(await getNthRow(4)).toBeInTheDocument();
    expect(await getNthRow(5)).toBeUndefined();
    expect(await screen.findByText('1–5 of more than 5')).toBeInTheDocument();
    expect(await getNextPageButton()).toBeEnabled();
    expect(await getPrevPageButton()).toBeDisabled();

    await changePageSize(10);

    expect(await getNthRow(0)).toHaveAttribute('data-id', '1');
    expect(await getNthRow(9)).toBeInTheDocument();
    expect(await getNthRow(10)).toBeUndefined();
    expect(await screen.findByText('1–10 of more than 10')).toBeInTheDocument();
    expect(await getNextPageButton()).toBeEnabled();
    expect(await getPrevPageButton()).toBeDisabled();
  });

  it('should navigate between pages properly', async () => {
    render(
      <FakeContextProvider>
        <TestComponent />
      </FakeContextProvider>,
    );

    expect(await getNthRow(0)).toHaveAttribute('data-id', '1');
    expect(await screen.findByText('1–5 of more than 5')).toBeInTheDocument();
    expect(await getNextPageButton()).toBeEnabled();
    expect(await getPrevPageButton()).toBeDisabled();

    await goToNextPage();

    expect(await getNthRow(0)).toHaveAttribute('data-id', '6');
    expect(await screen.findByText('6–10 of more than 10')).toBeInTheDocument();
    expect(await getNextPageButton()).toBeEnabled();
    expect(await getPrevPageButton()).toBeEnabled();

    // Last page.
    await goToNextPage();

    expect(await getNthRow(0)).toHaveAttribute('data-id', '11');
    expect(await screen.findByText('11–13 of 13')).toBeInTheDocument();
    expect(await getNextPageButton()).toBeDisabled();
    expect(await getPrevPageButton()).toBeEnabled();

    await goToPrevPage();

    expect(await getNthRow(0)).toHaveAttribute('data-id', '6');
    expect(await screen.findByText('6–10 of 13')).toBeInTheDocument();
    expect(await getNextPageButton()).toBeEnabled();
    expect(await getPrevPageButton()).toBeEnabled();
  });

  // TODO(vaghinak): There is an issue with changing the page size in the middle pages.
  // Based on aip-158 if user changes the page size we should stay on the same page,
  // but it turns out mui x DataGrid goes to the first page when total data count is
  // not known. Should be fixed somehow and added tests accordingly.
});
