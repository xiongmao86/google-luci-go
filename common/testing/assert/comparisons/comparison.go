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

package comparisons

import "go.chromium.org/luci/common/testing/assert/results"

// Comparison is the function that Assert/Check use to evaluate the `actual`
// value.
//
// Frequently, Comparison implementations may be returned as a closure over an
// expected value, such as:
//
//	Assert(t, someVariable, shouldEqual(100))
//
// But they may also be implemented directly, such as:
//
//	Assert(t, aPointer, shouldBeNil)
//
// If a Comparison returns nil, it means that the comparison passed.
// If a Comparison returns non-nil, it means that the comparison failed.
type Comparison[T any] func(actual T) *results.Result
