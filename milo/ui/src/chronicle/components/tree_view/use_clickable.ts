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

import { KeyboardEvent, useCallback } from 'react';

interface UseClickableOptions {
  onClick: () => void;
  // Optional: If the element is a button, it should have role="button".
  // If the element is a treeitem, it should have role="treeitem".
  // If the element is a link, it should have role="link".
  role?: string;
}

export function useClickable({ onClick, role }: UseClickableOptions) {
  const onKeyDown = useCallback(
    (e: KeyboardEvent) => {
      if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault();
        e.stopPropagation();
        onClick();
      }
    },
    [onClick],
  );

  return {
    onKeyDown,
    role,
    tabIndex: 0,
  };
}
