// Copyright 2022 The LUCI Authors.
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

import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from '@testing-library/react';

import { FakeContextProvider } from '@/testing_tools/fakes/fake_context_provider';

import { BuilderList } from './builder_list';
import { DEFAULT_TEST_PROJECT, SearchPage, SearchTarget } from './search_page';
import { TestList } from './test_list';

jest.mock('./builder_list', () => ({
  BuilderList: jest.fn(() => <></>),
}));

jest.mock('./test_list', () => ({
  TestList: jest.fn(() => <></>),
}));

jest.mock('./test_list', () => ({
  TestList: jest.fn(() => <></>),
}));

describe('SearchPage', () => {
  let mockedBuilderList: jest.MockedFunctionDeep<typeof BuilderList>;
  let mockedTestList: jest.MockedFunctionDeep<typeof TestList>;

  beforeEach(() => {
    jest.useFakeTimers();
    const url = `${window.location.protocol}//${window.location.host}${window.location.pathname}`;
    window.history.replaceState(null, '', url);
    mockedBuilderList = jest.mocked(BuilderList);
    mockedTestList = jest.mocked(TestList);
  });
  afterEach(() => {
    cleanup();
    mockedBuilderList.mockReset();
    mockedTestList.mockReset();
    jest.useRealTimers();
  });

  test('should throttle search query updates', () => {
    render(
      <FakeContextProvider>
        <SearchPage />
      </FakeContextProvider>
    );

    act(() => jest.advanceTimersByTime(10));
    fireEvent.change(screen.getByTestId('filter-input'), {
      target: { value: 'builder' },
    });
    act(() => jest.advanceTimersByTime(10));
    fireEvent.change(screen.getByTestId('filter-input'), {
      target: { value: 'builder-id' },
    });
    act(() => jest.advanceTimersByTime(10));
    fireEvent.change(screen.getByTestId('filter-input'), {
      target: { value: 'builder-id-with-suffix' },
    });
    act(() => jest.advanceTimersByTime(300));
    fireEvent.change(screen.getByTestId('filter-input'), {
      target: { value: 'another-builder' },
    });
    act(() => jest.advanceTimersByTime(10));
    fireEvent.change(screen.getByTestId('filter-input'), {
      target: { value: 'another-builder-id' },
    });
    act(() => jest.runAllTimers());

    expect(mockedBuilderList).toHaveBeenCalledWith(
      { searchQuery: '' },
      expect.anything()
    );
    expect(mockedBuilderList).not.toHaveBeenCalledWith(
      { searchQuery: 'builder' },
      expect.anything()
    );
    expect(mockedBuilderList).not.toHaveBeenCalledWith(
      { searchQuery: 'builder-id' },
      expect.anything()
    );
    expect(mockedBuilderList).toHaveBeenCalledWith(
      { searchQuery: 'builder-id-with-suffix' },
      expect.anything()
    );
    expect(mockedBuilderList).not.toHaveBeenCalledWith(
      { searchQuery: 'another-builder' },
      expect.anything()
    );
    expect(mockedBuilderList).toHaveBeenCalledWith(
      { searchQuery: 'another-builder-id' },
      expect.anything()
    );
  });

  test('should cancel search query updates when switching search targets', async () => {
    render(
      <FakeContextProvider>
        <SearchPage />
      </FakeContextProvider>
    );

    act(() => jest.advanceTimersByTime(10));
    fireEvent.change(screen.getByTestId('search-target'), {
      target: { value: SearchTarget.Builders },
    });
    fireEvent.change(screen.getByTestId('filter-input'), {
      target: { value: 'builder' },
    });
    act(() => jest.advanceTimersByTime(10));
    fireEvent.change(screen.getByTestId('search-target'), {
      target: { value: SearchTarget.Tests },
    });
    act(() => jest.advanceTimersByTime(10));
    fireEvent.change(screen.getByTestId('filter-input'), {
      target: { value: 'test-id' },
    });
    act(() => jest.runAllTimers());

    expect(mockedBuilderList).toHaveBeenCalledWith(
      { searchQuery: '' },
      expect.anything()
    );
    expect(mockedBuilderList).not.toHaveBeenCalledWith(
      { searchQuery: 'builder' },
      expect.anything()
    );
    expect(mockedTestList).toHaveBeenCalledWith(
      {
        project: DEFAULT_TEST_PROJECT,
        searchQuery: '',
      },
      expect.anything()
    );
    expect(mockedTestList).toHaveBeenCalledWith(
      {
        project: DEFAULT_TEST_PROJECT,
        searchQuery: 'test-id',
      },
      expect.anything()
    );
  });

  test('should read params from URL', async () => {
    render(
      <FakeContextProvider
        routerOptions={{ initialEntries: ['/?t=TESTS&tp=project&q=query'] }}
      >
        <SearchPage />
      </FakeContextProvider>
    );
    await act(() => jest.runAllTimersAsync());

    expect(mockedBuilderList).not.toHaveBeenCalled();
    expect(mockedTestList).toHaveBeenCalledWith(
      {
        project: 'project',
        searchQuery: 'query',
      },
      expect.anything()
    );
  });

  test('should sync params with URL', async () => {
    let search = '';
    render(
      <FakeContextProvider
        routerSubscriber={(s) => {
          search = s.location.search;
        }}
      >
        <SearchPage />
      </FakeContextProvider>
    );

    fireEvent.change(screen.getByTestId('search-target'), {
      target: { value: SearchTarget.Tests },
    });
    fireEvent.change(screen.getByTestId('project-input'), {
      target: { value: 'project' },
    });
    fireEvent.blur(screen.getByTestId('project-input'));
    fireEvent.change(screen.getByTestId('filter-input'), {
      target: { value: 'query' },
    });
    await act(async () => await jest.runAllTimersAsync());
    await act(async () => await jest.runAllTimersAsync());

    expect(search).toStrictEqual('?t=TESTS&tp=project&q=query');
  });
});
