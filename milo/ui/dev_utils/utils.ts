// Copyright 2024 The LUCI Authors.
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

/**
 * Get a boolean from the envDir.
 *
 * Return true/false if the value matches 'true'/'false' (case sensitive).
 * Otherwise, return null.
 */
export function getBoolEnv(
  envDir: Record<string, string | undefined>,
  key: string,
): boolean | null {
  const value = envDir[key];
  if (value === 'true') {
    return true;
  }
  if (value === 'false') {
    return false;
  }
  return null;
}

/**
 * Handles up/down key to move to next/prev siblings and space to click.
 * Also works with cltr+j/k for up/down respectively.
 */
export function keyboardUpDownHandler(e: React.KeyboardEvent) {
  const target = e.target as HTMLElement;
  const nextSibling = target?.nextSibling as HTMLElement | undefined;
  const prevSibling = target?.previousSibling as HTMLElement | undefined;
  switch (e.key) {
    case e.ctrlKey && 'j':
    case 'ArrowDown':
      nextSibling?.focus();
      e.stopPropagation();
      break;
    case e.ctrlKey && 'k':
    case 'ArrowUp':
      prevSibling?.focus();
      e.stopPropagation();
      break;
    case ' ':
      target.click();
      e.stopPropagation();
      break;
  }
}
