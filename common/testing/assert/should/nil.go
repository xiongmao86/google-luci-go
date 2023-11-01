// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package should

import (
	"reflect"

	"go.chromium.org/luci/common/testing/assert/assertimpl"
)

// BeNil returns a result that is nil if and only if x is the zero value of its type.
func BeNil[T any](x T) *assertimpl.Result {
	var zero T = reflect.Zero(reflect.TypeOf(x)).Interface().(T)
	if reflect.DeepEqual(zero, x) {
		return nil
	}
	return assertimpl.NewResult("should.BeNil")
}

// NotBeNil returns a result that is nil if and only if it is not the zero value of its type.
func NotBeNil[T any](x T) *assertimpl.Result {
	var zero T = reflect.Zero(reflect.TypeOf(x)).Interface().(T)
	if reflect.DeepEqual(zero, x) {
		return assertimpl.NewResult("should.NotBeNil")
	}
	return nil
}
