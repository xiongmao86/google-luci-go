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

package result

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
type Comparison[T any] func(actual T) *Result

// ToUntyped takes a Comparison[T] and produces a corresponding Comparison[interface{}].
// The returned function consumes an interface{}, tries to convert it to a T (panicking if it cannot), and
// then calls the original function.
//
// This method is intended to be used to get around limitations in the Go type system and allow you to,
// for example, store an array of Comparison[X]s where X is different each time.
func (f Comparison[T]) ToUntyped() Comparison[interface{}] {
	return Comparison[interface{}](func (actual interface{}) *Result {
		a := actual.(T)
		return f(a)
	})
}
