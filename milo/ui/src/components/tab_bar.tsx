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

import styled from '@emotion/styled';
import { ReactNode } from 'react';
import { Link } from 'react-router-dom';

export interface TabBarParams {
  readonly children: readonly ReactNode[] | ReactNode;
}

/**
 * The container of the tab headings.
 */
export function TabBar({ children }: TabBarParams) {
  return (
    <div
      style={{
        height: '25px',
        borderBottom: '1px solid var(--divider-color)',
        margin: '0 10px',
        paddingTop: '10px',
      }}
    >
      {children}
    </div>
  );
}

export interface TabParams {
  label: string;
  href: string;
  selected?: boolean;
  children?: readonly ReactNode[] | ReactNode;
}

const TabLink = styled(Link)`
  color: var(--default-text-color);
  padding: 7px 14px 7px 14px;
  fontsize: 110%;
  text-align: center;
  text-decoration: none;
  cursor: pointer;
`;

const SelectedTabLink = styled(TabLink)`
  font-weight: bold;
  border-bottom: 3px solid #dd4b39;
  padding-bottom: 4px;
`;

/**
 * A tab heading component. Should be placed in <TabBar />.
 * When a new tab is clicked, it can notify the parent
 * element via a callback and navigate to the link provided in the tab config.
 */
export function TabHeading({ label, href, selected, children }: TabParams) {
  const LinkComponent = selected ? SelectedTabLink : TabLink;

  return (
    <LinkComponent to={href}>
      {label}
      {children}
    </LinkComponent>
  );
}
