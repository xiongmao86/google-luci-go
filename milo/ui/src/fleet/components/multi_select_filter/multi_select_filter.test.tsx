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
  cleanup,
  fireEvent,
  act,
} from '@testing-library/react';
// import userEvent from '@testing-library/user-event';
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

// taken from /src/generic_libs/components/hotkey/hotkey.test.tsx
// function simulateKeyStroke(key: string) {
//   const event: KeyboardEventInit = {
//     bubbles: true,
//     composed: true,
//     keyCode: key.toUpperCase().charCodeAt(0),
//   };
//   const target = document.activeElement ?? document.body;
//
//   target.dispatchEvent(new KeyboardEvent('keydown', event));
//   target.dispatchEvent(new KeyboardEvent('keyup', event));
// }

function click(texts: string[]) {
  texts.forEach((txt) => fireEvent.click(screen.getByText(txt)));
}

const downKey = {
  key: 'ArrowDown',
  code: 'ArrowDown',
  charCode: 'ArrowDown'.charCodeAt(0),
};
const rightKey = {
  key: 'ArrowRight',
  code: 'ArrowRight',
};
const spaceKey = {
  key: ' ',
  code: 'Space',
};
const enterKey = {
  key: 'Enter',
  code: 'Enter',
};

describe('<MultiSelectFilter />', () => {
  beforeEach(() => {
    // jest.useFakeTimers();
  });

  afterEach(() => {
    // jest.useRealTimers();
    cleanup();
  });

  it('should be able to select options', async () => {
    render(<TestComponent />);

    // Click the first option
    click(['+ add filter', 'Option 1', 'The first option', 'Confirm']);
    expect(
      screen.queryByText('1 | [ Option 1 ]: The first option'),
    ).toBeInTheDocument();
    await act(() => jest.runAllTimersAsync());

    // Adding a value to the same option
    click([
      '1 | [ Option 1 ]: The first option',
      'The second option',
      'Confirm',
    ]);
    expect(
      screen.queryByText(
        '2 | [ Option 1 ]: The first option, The second option',
      ),
    ).toBeInTheDocument();
    await act(() => jest.runAllTimersAsync());

    // Selecting a different option
    click(['+ add filter', 'Option 2', 'The second option', 'Confirm']);
    expect(
      screen.queryByText(
        '2 | [ Option 1 ]: The first option, The second option',
      ),
    ).toBeInTheDocument();
    expect(
      screen.queryByText('1 | [ Option 2 ]: The second option'),
    ).toBeInTheDocument();
  });

  it('should cancel the selection when clicking on cancel', () => {
    render(<TestComponent />);

    click(['+ add filter', 'Option 1', 'The first option', 'Cancel']);
    expect(
      screen.queryByText('1 | [ Option 1 ]: The first option'),
    ).not.toBeInTheDocument();
  });

  it('should remove a filter when clicking on the x', () => {
    render(<TestComponent />);

    click(['+ add filter', 'Option 1', 'The first option', 'Confirm']);
    expect(
      screen.queryByText('1 | [ Option 1 ]: The first option'),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByTestId('CancelIcon'));
    expect(
      screen.queryByText('1 | [ Option 1 ]: The first option'),
    ).not.toBeInTheDocument();
  });

  it('should work with a keyboard', async () => {
    render(<TestComponent />);

    screen.getByText('+ add filter').parentElement!.focus();
    expect(document.activeElement).toContainHTML('+ add filter');
    await act(() => jest.runAllTimersAsync());

    // simulateKeyStroke('Enter');
    fireEvent.keyDown(document.activeElement!, enterKey);
    // userEvent.keyboard('{Enter}');
    expect(document.activeElement).toContainHTML('search');
    await act(() => jest.runAllTimersAsync());

    // simulateKeyStroke('ArrowDown');
    // simulateKeyStroke('ArrowDown');
    // simulateKeyStroke('ArrowRight');
    // userEvent.keyboard('{arrowDown}');
    // userEvent.keyboard('{arrowDown}');
    // userEvent.keyboard('{arrowRight}');
    fireEvent.keyDown(document.activeElement!, downKey);
    fireEvent.keyDown(document.activeElement!, downKey);
    fireEvent.keyDown(document.activeElement!, rightKey);

    expect(document.activeElement).toContainHTML('The first option');
    await act(() => jest.runAllTimersAsync());

    // simulateKeyStroke('Space');
    // simulateKeyStroke('Enter');
    // userEvent.keyboard('{space}');
    // userEvent.keyboard('{enter}');
    fireEvent.keyDown(document.activeElement!, spaceKey);
    fireEvent.keyDown(document.activeElement!, enterKey);
    // await act(() => jest.runAllTimersAsync());
    screen.debug();

    expect(
      screen.queryByText('1 | [ Option 1 ]: The first option'),
    ).toBeInTheDocument();
  });
});
