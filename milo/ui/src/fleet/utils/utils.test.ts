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

import { fireEvent } from '@testing-library/react';

import { keyboardUpDownHandler } from './utils';

describe('keyboardUpDownHandler with complex DOM', () => {
  let menu: HTMLElement;
  let searchInput: HTMLElement;
  let item1: HTMLElement;
  let item2: HTMLElement;
  let footerButton: HTMLElement;

  beforeEach(() => {
    menu = document.createElement('ul');
    menu.setAttribute('role', 'menu');

    const searchContainer = document.createElement('div');
    searchInput = document.createElement('input');
    searchInput.id = 'search';
    searchContainer.appendChild(searchInput);
    menu.appendChild(searchContainer);

    const listContainer = document.createElement('div');
    item1 = document.createElement('li');
    item1.setAttribute('role', 'menuitem');
    item1.tabIndex = 0;
    item2 = document.createElement('li');
    item2.setAttribute('role', 'menuitem');
    item2.tabIndex = 0;
    listContainer.appendChild(item1);
    listContainer.appendChild(item2);
    menu.appendChild(listContainer);

    const footer = document.createElement('div');
    footerButton = document.createElement('button');
    footerButton.tabIndex = -1;
    footer.appendChild(footerButton);
    menu.appendChild(footer);

    document.body.appendChild(menu);

    menu.addEventListener(
      'keydown',
      keyboardUpDownHandler as unknown as EventListener,
    );
  });

  afterEach(() => {
    document.body.removeChild(menu);
  });

  it('should move focus from search to the first item on ArrowDown', () => {
    searchInput.focus();
    fireEvent.keyDown(searchInput, { key: 'ArrowDown' });
    expect(document.activeElement).toBe(item1);
  });

  it('should move focus from the last item to the footer button on ArrowDown', () => {
    item2.focus();
    fireEvent.keyDown(item2, { key: 'ArrowDown' });
    expect(document.activeElement).toBe(footerButton);
  });

  it('should wrap focus from the footer button to the search input on ArrowDown', () => {
    footerButton.focus();
    fireEvent.keyDown(footerButton, { key: 'ArrowDown' });
    expect(document.activeElement).toBe(searchInput);
  });

  it('should move focus from the first item to the search input on ArrowUp', () => {
    item1.focus();
    fireEvent.keyDown(item1, { key: 'ArrowUp' });
    expect(document.activeElement).toBe(searchInput);
  });

  it('should move focus from the search input to the footer button on ArrowUp', () => {
    searchInput.focus();
    fireEvent.keyDown(searchInput, { key: 'ArrowUp' });
    expect(document.activeElement).toBe(footerButton);
  });
});
