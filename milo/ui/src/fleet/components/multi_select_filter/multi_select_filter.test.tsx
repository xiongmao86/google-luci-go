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

import {
  screen,
  render,
  act,
  cleanup,
  fireEvent,
} from '@testing-library/react';
import { useState } from 'react';

import { FILTER_OPTIONS } from './mock_data';
import { SelectedFilters } from './types';

import { MultiSelectFilter } from '.';

const TestComponent = () => {
  const [selectedOptions, setSelectedOptions] = useState<SelectedFilters>({});
  return (
    <MultiSelectFilter
      filterOptions={FILTER_OPTIONS}
      selectedOptions={selectedOptions}
      setSelectedOptions={setSelectedOptions}
    />
  );
};

describe('<BaseLayout />', () => {
  beforeEach(() => {
    jest.setTimeout(60_000);
    jest.useFakeTimers();
  });

  afterEach(() => {
    jest.useRealTimers();
    cleanup();
  });

  it('should have a description TODO', async () => {
    render(<TestComponent />);
    // await act(() => jest.runAllTimersAsync());

    fireEvent.click(screen.getByText('+ add filter')!);
    // await act(() => jest.runAllTimersAsync());

    fireEvent.click(screen.getByText('Option 1')!);
    screen.debug();

    fireEvent.click(screen.getByText('The first option')!);
    console.log('Before');
    screen.debug();
    await act(() => jest.runAllTimersAsync());
    console.log('After');
    screen.debug();

    expect(false).toBeTruthy();
  });
});
