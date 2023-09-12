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

/**
 * Escape RegExp special characters. Adapted from [escape-string-regexp][1].
 * We do not use [escape-string-regexp][1] directly because [ES module cannot
 * be imported by Vite's config file for SPA][2].
 *
 * [1]: https://github.com/sindresorhus/escape-string-regexp/blob/main/index.js
 * [2]: https://vitejs.dev/guide/troubleshooting.html#this-package-is-esm-only
 */
export function escapeStringRegexp(str: string) {
  return str.replace(/[|\\{}()[\]^$+*?.]/g, '\\$&').replace(/-/g, '\\x2d');
}
