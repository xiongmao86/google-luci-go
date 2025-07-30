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

import { useQuery } from '@tanstack/react-query';
import { fireEvent, render, screen } from '@testing-library/react';

import { FakeContextProvider } from '@/testing_tools/fakes/fake_context_provider';

import { RriSummaryHeader } from './rri_summary_header';
import { useRriFilters } from './use_rri_filters';

jest.mock('@tanstack/react-query', () => ({
  ...jest.requireActual('@tanstack/react-query'),
  useQuery: jest.fn(),
}));

jest.mock('./use_rri_filters', () => ({
  useRriFilters: jest.fn(),
}));

describe('RriSummaryHeader', () => {
  beforeEach(() => {
    (useRriFilters as jest.Mock).mockReturnValue({
      filterData: {},
      setFilters: jest.fn(),
      aipString: '',
    });
    (useQuery as jest.Mock).mockReturnValue({
      data: {
        inProgress: 1,
        completed: 2,
        materialSourcing: 3,
        build: 4,
        qa: 5,
        config: 6,
        total: 21,
      },
      isLoading: false,
      isError: false,
    });
  });

  it('should render the metrics', () => {
    render(
      <FakeContextProvider>
        <RriSummaryHeader />
      </FakeContextProvider>,
    );
    expect(screen.getByText('In Progress')).toBeInTheDocument();
    expect(screen.getByText('1')).toBeInTheDocument();
    expect(screen.getByText('Completed')).toBeInTheDocument();
    expect(screen.getByText('2')).toBeInTheDocument();
    expect(screen.getByText('Material Sourcing')).toBeInTheDocument();
    expect(screen.getByText('3')).toBeInTheDocument();
    expect(screen.getByText('Build')).toBeInTheDocument();
    expect(screen.getByText('4')).toBeInTheDocument();
    expect(screen.getByText('QA')).toBeInTheDocument();
    expect(screen.getByText('5')).toBeInTheDocument();
    expect(screen.getByText('Config')).toBeInTheDocument();
    expect(screen.getByText('6')).toBeInTheDocument();
  });

  it('should call setFilters when a metric is clicked', () => {
    const setFilters = jest.fn();
    (useRriFilters as jest.Mock).mockReturnValue({
      filterData: {},
      setFilters: setFilters,
      aipString: '',
    });
    render(
      <FakeContextProvider>
        <RriSummaryHeader />
      </FakeContextProvider>,
    );
    fireEvent.click(screen.getByText('In Progress'));
    expect(setFilters).toHaveBeenCalledWith({
      fulfillment_status: ['IN_PROGRESS'],
    });
  });
});
