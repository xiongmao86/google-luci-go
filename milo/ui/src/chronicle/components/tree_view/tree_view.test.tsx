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

import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { act } from 'react';

import { useDeclareTabId } from '@/generic_libs/components/routed_tabs/context';

import { Component as TreeView } from './tree_view';

(
  global as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

jest.mock('@/generic_libs/components/routed_tabs/context', () => ({
  useDeclareTabId: jest.fn(),
}));

describe('TreeView', () => {
  beforeEach(() => {
    jest.mocked(useDeclareTabId).mockReturnValue();
  });

  it('should render the tree view with fake graph data', () => {
    render(<TreeView />);
    expect(
      screen.getByPlaceholderText('Filter nodes... (/ to focus)'),
    ).toBeInTheDocument();
    // The fake graph has more than one root, so we can check for one of them.
    expect(screen.getAllByRole('treeitem').length).toBeGreaterThan(0);
  });

  it('should display "No nodes match your filter." when search query does not match any node', async () => {
    const user = userEvent.setup();
    render(<TreeView />);
    const searchInput = screen.getByPlaceholderText(
      'Filter nodes... (/ to focus)',
    );
    await act(async () => {
      await user.type(searchInput, 'non-existent-node');
    });
    expect(screen.getByText('No nodes match your filter.')).toBeInTheDocument();
  });

  it('should display the inspector panel when a node is selected', async () => {
    const user = userEvent.setup();
    render(<TreeView />);
    const treeItems = screen.getAllByRole('treeitem');
    expect(treeItems.length).toBeGreaterThan(0);
    const nodeToClick = treeItems[0];
    const nodeLabel = nodeToClick.textContent || '';

    await act(async () => {
      await user.click(nodeToClick);
    });

    // The inspector panel should be visible.
    const inspectorPanel = screen.getByLabelText('Inspector Panel');
    expect(inspectorPanel).toBeInTheDocument();

    // The inspector panel should have the correct title.
    // The text might be split across multiple elements, so we use a text matcher function.
    expect(within(inspectorPanel).getByText(nodeLabel)).toBeInTheDocument();
  });

  it('should filter the tree when a search query is entered', async () => {
    const user = userEvent.setup();
    render(<TreeView />);
    const tree = screen.getByRole('tree');

    // Build node 1
    const firstNode = within(tree).getAllByRole('treeitem')[1];
    const nodeToVanish = firstNode.textContent || '';
    // Node 20 won't have any relationship to build 1
    const secondNode = within(tree).getAllByRole('treeitem')[20];
    const nodeToKeep = secondNode.textContent || '';

    const searchInput = screen.getByPlaceholderText(
      'Filter nodes... (/ to focus)',
    );
    await act(async () => {
      await user.type(searchInput, nodeToKeep);
    });
    expect(within(tree).queryByText(nodeToVanish)).not.toBeInTheDocument();
    expect(within(tree).getByText(nodeToKeep)).toBeInTheDocument();
  });
});
