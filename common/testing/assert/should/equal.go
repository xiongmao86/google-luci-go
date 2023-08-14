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
	"sync"

	"github.com/google/go-cmp/cmp"
	"go.chromium.org/luci/common/testing/assert/comparisons"
	"go.chromium.org/luci/common/testing/assert/results"
	"google.golang.org/protobuf/testing/protocmp"
)

// Resemble returns a Comparison which checks if the actual value 'resembles'
// `expected`.
//
// Semblance is computed with "github.com/google/go-cmp/cmp", and this
// function accepts additional cmp.Options to allow for handling of different
// types/fields/filtering proto Message semantics, etc.
//
// For convenience, `opts` implicitly includes:
//   - "google.golang.org/protobuf/testing/protocmp".Transform()
//
// Which should allow it to correctly
func Resemble[T any](expected T, opts ...cmp.Option) comparisons.Comparison[T] {
	cmpName := "should.Resemble"
	rtype := reflect.TypeOf(expected)

	allOpts := func() []cmp.Option {
		resembleOptsMu.RLock()
		defer resembleOptsMu.RUnlock()
		allOpts := make([]cmp.Option, 0, len(resembleOpts)+len(opts))
		allOpts = append(allOpts, resembleOpts...)
		allOpts = append(allOpts, opts...)
		return allOpts
	}()

	return func(actual T) (ret *results.Result) {
		diff, simple := results.ComputeDiff(actual, expected, allOpts...)
		if len(diff) == 0 {
			return nil
		}
		return results.NewResult(cmpName, rtype).SetRawDiff(diff, simple)
	}
}

// NotResemble negates the resemble check.
func NotResemble[T any](expected T, opts ...cmp.Option) comparisons.Comparison[T] {
	cmpName := "should.NotResemble"
	rtype := reflect.TypeOf(expected)

	return func(actual T) (ret *results.Result) {
		if Resemble(expected, opts...)(actual) != nil {
			return nil
		}
		return results.NewResult(cmpName, rtype).Because(`unexpectedly resembles something`)
	}
}

var resembleOptsMu sync.RWMutex
var resembleOpts = []cmp.Option{
	protocmp.Transform(),
}

// AddResembleCmpOptions allows you to add to the set of default cmp.Options
// that should.Resemble uses.
//
// This should be used e.g. in TestMain of your test program, or in an init()
// function in your test.
func AddResembleCmpOptions(opts ...cmp.Option) {
	resembleOptsMu.Lock()
	defer resembleOptsMu.Unlock()
	resembleOpts = append(resembleOpts, opts...)
}

// Equal returns a Comparison which checks if the actual value is identical
// to the expected (same exact type, same underlying value).
//
// Note that for pointer types this means that both `actual` and `expected` must
// point to exactly the same object.
//
// Note we have to insist on a type constraint of `any` not `comparable` because of
// the folloiwng test in the corpus, which compares two maps.
//
//	func TestUpdateContainerImagesLocallyCmd_UpdateSK(t *testing.T) {
//		t.Parallel()
//		ftt.Parallel("Cmd with updates", t, func(t *ftt.Test) {
//			ctx := context.Background()
//			sk := &data.PreLocalTestStateKeeper{}
//			cmd := commands.NewUpdateContainerImagesLocallyCmd()
//			cmd.Containers = map[string]*api.ContainerImageInfo{
//				"test": {
//					Name: "testcontainer",
//				},
//			}
//			err := cmd.UpdateStateKeeper(ctx, sk)
//			Assert(t, err, should.BeNil)
//			Assert(t, sk.ContainerImages, should.Equal(cmd.Containers))
//		})
//	}
func Equal[T any](expected T) comparisons.Comparison[any] {
	cmpName := "should.Equal"
	rtype := reflect.TypeOf(expected)

	return func(actual any) (ret *results.Result) {
		if reflect.TypeOf(actual) != rtype {
			return results.NewResult(cmpName, rtype).
				Because("Type of actual does not match (is `%T`)", actual)
		}
		if reflect.DeepEqual(actual, expected) {
			return nil
		}

		return results.NewResult(cmpName, rtype).
			Actual(actual).Expected(expected)
	}
}

// NotEqual returns a Comparison which checks if the actual value is not
// identical to the expected (same exact type, different underlying value).
//
// Note that for pointer types this means that both `actual` and `expected` must
// point to exactly the same object.
func NotEqual[T comparable](expected T) comparisons.Comparison[any] {
	cmpName := "should.NotEqual"
	rtype := reflect.TypeOf(expected)

	return func(actual any) (ret *results.Result) {
		if reflect.TypeOf(actual) != rtype {
			return results.NewResult(cmpName, rtype).
				Because("Type of actual does not match (is `%T`)", actual)
		}
		if actual != expected {
			return nil
		}

		return results.NewResult(cmpName, rtype).AddValue("Value", actual)
	}
}

// BeTrue is a Comparison[bool] which asserts that the actual value is `true`.
func BeTrue(actual bool) *results.Result {
	if actual {
		return nil
	}
	return results.NewResult("should.BeTrue")
}

// BeFalse is a Comparison[bool] which asserts that the actual value is `false`.
func BeFalse(actual bool) *results.Result {
	if !actual {
		return nil
	}
	return results.NewResult("should.BeFalse")
}
