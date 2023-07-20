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

// Disable all logging functions to reduce noise in jest unit tests.
// Comparing to disable all logging functions on `self.console` directly, this
// allows us to
// 1. preserve logs from 3rd party libraries, which may contain important
//    debugging information, and
// 2. allow us to use `console.log/warn/error/etc` for debugging purpose during
//    local development.
export const logging = Object.fromEntries(
  Object.keys(console).map((k) => [k, jest.fn()])
);
