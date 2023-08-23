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

import { forwardRef } from 'react';
import { Link, LinkProps } from 'react-router-dom';

export interface HrefLinkProps extends Omit<LinkProps, 'to'> {
  readonly href: string;
}

/**
 * The same as `<Link />` from `'react-router-dom'` except that `href` prop
 * is used instead of `to`. Therefore `HrefLink` can be used as drop-in
 * replacement for `a` when composing components.
 *
 * Comparing to a `<Link />` from `'@mui/material'`, `href` is resolved by
 * 'react-router-dom'` as a relative link.
 */
export const RelativeLink = forwardRef(function HrefLink({
  href,
  ...otherProps
}: HrefLinkProps) {
  const linkProps = { ...otherProps, to: href };
  return <Link {...linkProps} />;
});
