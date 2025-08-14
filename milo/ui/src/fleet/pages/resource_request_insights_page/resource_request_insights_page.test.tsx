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

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import {
  render,
  screen,
  fireEvent,
  within,
  waitFor,
  act,
} from '@testing-library/react';

import { FakeContextProvider } from '@/testing_tools/fakes/fake_context_provider';

import { ResourceRequestListPage } from './resource_request_insights_page';

const mockListResourceRequests = jest.fn();
const mockGetResourceRequestStats = jest.fn();
const mockGetResourceRequestsMultiselectFilterValues = jest.fn();

jest.mock('@/fleet/hooks/prpc_clients', () => ({
  useFleetConsoleClient: () => ({
    ListResourceRequests: {
      query: (req: { filter: string }) => ({
        queryKey: ['ListResourceRequests', req.filter],
        queryFn: () => mockListResourceRequests(req),
      }),
    },
    CountResourceRequests: {
      query: (req: { filter: string }) => ({
        queryKey: ['CountResourceRequests', req.filter],
        queryFn: () => mockGetResourceRequestStats(req),
      }),
    },
    GetResourceRequestsMultiselectFilterValues: {
      query: () => ({
        queryKey: ['GetResourceRequestsMultiselectFilterValues'],
        queryFn: () => mockGetResourceRequestsMultiselectFilterValues(),
      }),
    },
  }),
}));

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: false,
    },
  },
});

describe('ResourceRequestListPage', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    queryClient.clear();

    mockListResourceRequests.mockResolvedValue({
      resourceRequests: [
        {
          resourceRequestId: 'rr1',
          resourceGroups: [],
          fulfillmentStatus: 'FULFILLED',
        },
        {
          resourceRequestId: 'rr2',
          resourceGroups: [],
          fulfillmentStatus: 'IN_PROGRESS',
        },
      ],
      nextPageToken: '',
    });
    mockGetResourceRequestStats.mockResolvedValue({
      inProgress: 1,
      completed: 1,
      materialSourcing: 0,
      build: 0,
      qa: 0,
      config: 0,
      total: 2,
    });
    mockGetResourceRequestsMultiselectFilterValues.mockResolvedValue({});
  });

  const renderPage = () => {
    return render(
      <QueryClientProvider client={queryClient}>
        <FakeContextProvider>
          <ResourceRequestListPage />
        </FakeContextProvider>
      </QueryClientProvider>,
    );
  };

  it('should render the page with initial data', async () => {
    renderPage();

    await act(async () => {
      await waitFor(() => {
        expect(screen.queryByTestId('loading-spinner')).not.toBeInTheDocument();
      });
    });

    expect(await screen.findByText('rr1')).toBeInTheDocument();
    expect(await screen.findByText('rr2')).toBeInTheDocument();
  });

  it('should filter the table when a summary card is clicked', async () => {
    renderPage();

    await act(async () => {
      await waitFor(() => {
        expect(screen.queryByTestId('loading-spinner')).not.toBeInTheDocument();
      });
    });
    await screen.findByText('rr1');

    fireEvent.click(screen.getByText('In Progress'));

    mockListResourceRequests.mockResolvedValue({
      resourceRequests: [
        {
          resourceRequestId: 'rr2',
          resourceGroups: [],
          fulfillmentStatus: 'IN_PROGRESS',
        },
      ],
      nextPageToken: '',
    });

    await act(async () => {
      await waitFor(() => {
        expect(mockListResourceRequests).toHaveBeenCalledWith(
          expect.objectContaining({
            filter: '(fulfillment_status = "IN_PROGRESS")',
          }),
        );
      });
    });

    await waitFor(async () => {
      expect(await screen.findByText('rr2')).toBeInTheDocument();
      expect(screen.queryByText('rr1')).not.toBeInTheDocument();
    });
  });

  it('should allow adding and removing filters', async () => {
    renderPage();

    await act(async () => {
      await waitFor(() => {
        expect(screen.queryByTestId('loading-spinner')).not.toBeInTheDocument();
      });
    });
    await screen.findByText('rr1');

    const filterButton = screen.getByRole('button', { name: /add filter/i });
    fireEvent.click(filterButton);

    const menu = await screen.findByRole('menu');
    fireEvent.click(within(menu).getByText('Resource Request ID'));

    const input = await screen.findByLabelText('Resource Request ID');
    fireEvent.change(input, { target: { value: 'rr1' } });
    fireEvent.keyDown(input, { key: 'Enter', code: 'Enter' });

    mockListResourceRequests.mockResolvedValue({
      resourceRequests: [
        {
          resourceRequestId: 'rr1',
          resourceGroups: [],
          fulfillmentStatus: 'FULFILLED',
        },
      ],
      nextPageToken: '',
    });

    await act(async () => {
      await waitFor(() => {
        expect(mockListResourceRequests).toHaveBeenCalledWith(
          expect.objectContaining({
            filter: '(rr_id = "rr1")',
          }),
        );
      });
    });

    await waitFor(async () => {
      expect(await screen.findByText('rr1')).toBeInTheDocument();
      expect(screen.queryByText('rr2')).not.toBeInTheDocument();
    });

    const chip = screen.getByText('rr_id: rr1');
    const deleteButton = within(chip.closest('.MuiChip-root')!).getByTestId(
      'CancelIcon',
    );
    fireEvent.click(deleteButton);

    mockListResourceRequests.mockResolvedValue({
      resourceRequests: [
        {
          resourceRequestId: 'rr1',
          resourceGroups: [],
          fulfillmentStatus: 'FULFILLED',
        },
        {
          resourceRequestId: 'rr2',
          resourceGroups: [],
          fulfillmentStatus: 'IN_PROGRESS',
        },
      ],
      nextPageToken: '',
    });

    await act(async () => {
      await waitFor(() => {
        expect(mockListResourceRequests).toHaveBeenCalledWith(
          expect.objectContaining({
            filter: '',
          }),
        );
      });
    });

    await waitFor(async () => {
      expect(await screen.findByText('rr1')).toBeInTheDocument();
      expect(await screen.findByText('rr2')).toBeInTheDocument();
    });
  });
});
