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
import { renderHook } from '@testing-library/react';

import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';
// eslint-disable-next-line max-len
import { GetResourceRequestsMultiselectFilterValuesResponse } from '@/proto/go.chromium.org/infra/fleetconsole/api/fleetconsolerpc/service.pb';

import { getSortedMultiselectElements, useRriFilters } from './use_rri_filters';

jest.mock('@/generic_libs/hooks/synced_search_params', () => ({
  useSyncedSearchParams: jest.fn(),
}));

jest.mock('@/fleet/hooks/prpc_clients', () => ({
  useFleetConsoleClient: jest.fn(() => ({
    GetResourceRequestsMultiselectFilterValues: {
      query: jest.fn(),
    },
  })),
}));

jest.mock('@tanstack/react-query', () => ({
  ...jest.requireActual('@tanstack/react-query'),
  useQuery: jest.fn(),
}));

const MOCK_FILTER_VALUES =
  GetResourceRequestsMultiselectFilterValuesResponse.fromPartial({
    rrIds: ['rr-id-1', 'rr-id-2', 'abc-123', 'xyz-123'],
  });

describe('getSortedMultiselectElements', () => {
  it('should perform fuzzy sort based on search query', () => {
    const result = getSortedMultiselectElements(
      MOCK_FILTER_VALUES,
      'rr_id',
      '123',
    );
    expect(result.map((r) => r.el.value)).toEqual([
      'abc-123',
      'xyz-123',
      'rr-id-1',
      'rr-id-2',
    ]);
    expect(result[0].score).toBeGreaterThan(result[2].score);
  });

  it('should boost initial selections to the top', () => {
    const result = getSortedMultiselectElements(
      MOCK_FILTER_VALUES,
      'rr_id',
      '',
      ['rr-id-2', 'xyz-123'],
    );
    expect(result.map((r) => r.el.value)).toEqual([
      'rr-id-2',
      'xyz-123',
      'abc-123',
      'rr-id-1',
    ]);
  });

  it('should boost initial selections to the top with search query', () => {
    const result = getSortedMultiselectElements(
      MOCK_FILTER_VALUES,
      'rr_id',
      '1',
      ['rr-id-2', 'xyz-123'],
    );
    expect(result.map((r) => r.el.value)).toEqual([
      'xyz-123',
      'abc-123',
      'rr-id-1',
      'rr-id-2',
    ]);
  });

  it('should handle empty search query', () => {
    const result = getSortedMultiselectElements(
      MOCK_FILTER_VALUES,
      'rr_id',
      '',
    );
    expect(result.map((r) => r.el.value)).toEqual([
      'abc-123',
      'rr-id-1',
      'rr-id-2',
      'xyz-123',
    ]);
  });

  it('should return empty array for unknown option', () => {
    const result = getSortedMultiselectElements(
      MOCK_FILTER_VALUES,
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      'non_existent_key' as any,
      '',
    );
    expect(result).toEqual([]);
  });
});

describe('useRriFilters', () => {
  beforeEach(() => {
    (useQuery as jest.Mock).mockReturnValue({
      data: GetResourceRequestsMultiselectFilterValuesResponse.fromPartial({}),
      isPending: false,
      isError: false,
    });
  });
  it('should parse filters from search params', () => {
    (useSyncedSearchParams as jest.Mock).mockReturnValue([
      new URLSearchParams(
        'filters=rr_id%3D(rr-id-1%7Crr-id-2)%26fulfillment_status%3D(IN_PROGRESS)',
      ),
      jest.fn(),
    ]);
    const { result } = renderHook(() => useRriFilters());
    expect(result.current.filterData).toEqual({
      rr_id: ['rr-id-1', 'rr-id-2'],
      fulfillment_status: ['IN_PROGRESS'],
    });
  });

  it('should set filters in search params', () => {
    const setSearchParams = jest.fn();
    (useSyncedSearchParams as jest.Mock).mockReturnValue([
      new URLSearchParams(),
      setSearchParams,
    ]);
    const { result } = renderHook(() => useRriFilters());
    result.current.setFilters({
      rr_id: ['rr-id-1', 'rr-id-2'],
      fulfillment_status: ['IN_PROGRESS'],
    });
    expect(setSearchParams).toHaveBeenCalled();
  });

  it('should generate an AIP string from filters', () => {
    (useSyncedSearchParams as jest.Mock).mockReturnValue([
      new URLSearchParams(
        'filters=rr_id%3D(rr-id-1%7Crr-id-2)%26fulfillment_status%3D(IN_PROGRESS)',
      ),
      jest.fn(),
    ]);
    const { result } = renderHook(() => useRriFilters());
    expect(result.current.aipString).toEqual(
      '(rr_id = "rr-id-1" OR rr_id = "rr-id-2") AND (fulfillment_status = "IN_PROGRESS")',
    );
  });

  it('should return the correct label for a filter', () => {
    (useSyncedSearchParams as jest.Mock).mockReturnValue([
      new URLSearchParams(),
      jest.fn(),
    ]);
    const { result } = renderHook(() => useRriFilters());
    expect(
      result.current.getSelectedFilterLabel('rr_id', ['rr-id-1', 'rr-id-2']),
    ).toEqual('RR ID: rr-id-1, rr-id-2');
  });
});
