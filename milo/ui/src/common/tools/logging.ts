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

interface Logging extends Console {
  /**
   * @deprecated Message should be rendered to DOM instead.
   */
  log: Console['log'];
}

/**
 * Same as `self.console` except that
 * 1. `.log` is deprecated to encourage displaying message via DOM, and
 * 2. logging can easily be disabled in tests without affecting logs from 3rd
 *    party libraries (see `./__mocks__/logging.ts`).
 */
export const logging: Logging = console;
