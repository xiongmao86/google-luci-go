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

import { OutputTestResultBundle } from '@/test_verdict/types';

export function getFirstInterestingResultIndex(
  results: readonly OutputTestResultBundle[],
) {
  // The default result is either the first failed result or the first result.
  const firstFailedIndex = results.findIndex((e) => !e.result?.expected);
  return firstFailedIndex >= 0 ? firstFailedIndex : 0;
}
