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

package should

import (
	"reflect"

	"github.com/google/go-cmp/cmp"
	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/diff"
	"go.chromium.org/luci/common/testing/assert/result"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"
)

// Resemble returns a Comparison which checks if the actual value 'resembles'
// `target`.
//
// Semblance is computed with "github.com/google/go-cmp/cmp", and this
// function accepts additional cmp.Options to allow for handling of different
// types/fields/filtering proto Message semantics, etc.
//
// For convenience, `opts` implicitly includes:
//   - "google.golang.org/protobuf/testing/protocmp".Transform()
//
// Which should allow it to correctly
func Resemble[T proto.Message](target T, opts ...cmp.Option) assert.Comparison[T] {
	cmpName := "should.Resemble"
	rtype := reflect.TypeOf(target)

	allOpts := make([]cmp.Option, 0, 1+len(opts))
	allOpts = append(allOpts, protocmp.Transform())
	allOpts = append(allOpts, opts...)

	return func(actual T) (ret *result.Failure) {
		diff := diff.Compute(actual, target, allOpts...)
		if len(diff) == 0 {
			return nil
		}

		return &result.Failure{
			Comparison:      cmpName,
			ComparisonTypes: rtype.Name(),
			SuppressActual:  true,
			Diff:            diff,
		}
	}
}

// Equal returns a Comparison which checks if the actual value is identical
// to the target (same exact type, same underlying value).
//
// Note that for pointer types this means that both `actual` and `target` must
// point to exactly the same object.
func Equal[T comparable](target T) assert.Comparison[T] {
	cmpName := "should.Equal"
	rtype := reflect.TypeOf(target)

	return func(actual T) (ret *result.Failure) {
		if actual == target {
			return nil
		}

		return &result.Failure{
			Comparison:      cmpName,
			ComparisonTypes: rtype.Name(),
			Expected:        target,
		}
	}
}

// NotEqual returns a Comparison which checks if the actual value is not
// identical to the target (same exact type, different underlying value).
//
// Note that for pointer types this means that both `actual` and `target` must
// point to exactly the same object.
func NotEqual[T comparable](target T) assert.Comparison[T] {
	cmpName := "should.NotEqual"
	rtype := reflect.TypeOf(target)

	return func(actual T) (ret *result.Failure) {
		if actual != target {
			return nil
		}

		return &result.Failure{
			Comparison:      cmpName,
			ComparisonTypes: rtype.Name(),
			Expected:        target,
		}
	}
}

// BeTrue is a Comparison[bool] which asserts that the actual value is `true`.
func BeTrue(actual bool) *result.Failure {
	if actual {
		return nil
	}
	return &result.Failure{
		Comparison: "should.BeTrue",
	}
}

// BeFalse is a Comparison[bool] which asserts that the actual value is `false`.
func BeFalse(actual bool) *result.Failure {
	if !actual {
		return nil
	}
	return &result.Failure{
		Comparison: "should.BeFalse",
	}
}
