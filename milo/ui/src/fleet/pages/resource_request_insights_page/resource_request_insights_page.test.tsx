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

import { fireEvent, render, screen, within } from '@testing-library/react';

import { FakeContextProvider } from '@/testing_tools/fakes/fake_context_provider';

import { ResourceRequestListPage } from './resource_request_insights_page';
import { RriFilterKey, RriFilters, useRriFilters } from './use_rri_filters';

// Mock the useRriFilters hook
jest.mock('./use_rri_filters', () => ({
  ...jest.requireActual('./use_rri_filters'),
  useRriFilters: jest.fn(),
}));

// Mock the ResourceRequestTable component as it is not the focus of this test
jest.mock('./resource_requests_table', () => ({
  ResourceRequestTable: () => {
    return <div data-testid="resource-request-table" />;
  },
}));

// Mock the RriSummaryHeader component
jest.mock('./rri_summary_header', () => ({
  RriSummaryHeader: () => {
    return <div data-testid="rri-summary-header" />;
  },
}));

describe('<ResourceRequestListPage />', () => {
  beforeEach(() => {
    (useRriFilters as jest.Mock).mockReturnValue({
      filterComponents: [],
      filterData: {},
      setFilters: jest.fn(),
      getSelectedFilterLabel: jest.fn().mockReturnValue(''),
    });
  });

  it('should render child components', async () => {
    render(
      <FakeContextProvider>
        <ResourceRequestListPage />
      </FakeContextProvider>,
    );
    // The loading spinner is in a component that is mocked out for other tests,
    // so we just check that the other components are rendered.
    expect(screen.getByTestId('resource-request-table')).toBeInTheDocument();
    expect(screen.getByTestId('rri-summary-header')).toBeInTheDocument();
  });

  describe('with filters', () => {
    const setFilters = jest.fn();
    const filterData: RriFilters = {
      rr_id: ['rr1'],
      fulfillment_status: ['fulfilled'],
    };

    beforeEach(() => {
      setFilters.mockClear();
      (useRriFilters as jest.Mock).mockReturnValue({
        filterComponents: [
          {
            value: 'rr_id',
            optionsComponent: () => <div data-testid="rr-id-filter" />,
          },
          {
            value: 'fulfillment_status',
            optionsComponent: () => <div data-testid="state-filter" />,
          },
        ],
        filterData,
        setFilters,
        getSelectedFilterLabel: (
          key: RriFilterKey,
          value: RriFilters[RriFilterKey],
        ) => {
          if (key === 'fulfillment_status') {
            return `status: ${(value as RriFilters['fulfillment_status'])?.join(
              ',',
            )}`;
          }
          if (key === 'rr_id') {
            return `rr_id: ${(value as RriFilters['rr_id'])?.join(',')}`;
          }
          return `${key}: ${value}`;
        },
      });
    });

    it('should display selected filters as chips', () => {
      render(
        <FakeContextProvider>
          <ResourceRequestListPage />
        </FakeContextProvider>,
      );

      expect(screen.getByText('rr_id: rr1')).toBeInTheDocument();
      expect(screen.getByText('status: fulfilled')).toBeInTheDocument();
    });

    it('should remove a filter when a chip is deleted', () => {
      render(
        <FakeContextProvider>
          <ResourceRequestListPage />
        </FakeContextProvider>,
      );

      const rrIdChip = screen.getByText('rr_id: rr1');
      const chipElement = rrIdChip.closest('.MuiChip-root') as HTMLElement;
      expect(chipElement).not.toBeNull();
      // The delete button is the sibling of the label.
      const deleteButton = within(chipElement).getByTestId('CancelIcon');
      expect(deleteButton).not.toBeNull();
      fireEvent.click(deleteButton);

      expect(setFilters).toHaveBeenCalledWith({
        ...filterData,
        rr_id: undefined,
      });
    });
  });
});
