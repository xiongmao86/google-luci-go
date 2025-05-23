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

import { SvgIcon, SvgIconProps } from '@mui/material';

/**
 * Renders an upward-pointing caret icon (expand less) based on the provided SVG path.
 * Typically used to indicate an expanded tree node that can be collapsed.
 */
export const CustomExpandLessIcon = (props: SvgIconProps) => (
  <SvgIcon {...props} viewBox="0 0 24 24">
    <path
      d="M18.59 16.41L20 15L12 7L4 15L5.41 16.41L12 9.83L18.59 16.41Z"
      fill="#5F6368"
    />
  </SvgIcon>
);
