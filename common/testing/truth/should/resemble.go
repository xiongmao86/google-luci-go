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

package should

import (
	"reflect"
	"sync"

	"github.com/google/go-cmp/cmp"

	"go.chromium.org/luci/common/testing/truth/comparison"
	"go.chromium.org/luci/common/testing/typed"
)

var resembleOptionCacheMu sync.RWMutex
var resembleOptionCache = map[reflect.Type][]cmp.Option{}

func extractAllowUnexportedFrom(typ reflect.Type) []cmp.Option {
	resembleOptionCacheMu.RLock()
	val, ok := resembleOptionCache[typ]
	resembleOptionCacheMu.RUnlock()
	if ok {
		return val
	}

	resembleOptionCacheMu.Lock()
	defer resembleOptionCacheMu.Unlock()
	return extractAllowUnexportedFromLocked(typ)
}

func extractAllowUnexportedFromLocked(typ reflect.Type) []cmp.Option {
	if val, ok := resembleOptionCache[typ]; ok {
		// could be returning []cmp.Option or nil, if something higher in the stack
		// is already working on `typ`, in the case of a recursive type.
		return val
	}

	switch typ.Kind() {
	case reflect.Struct:
		var ret []cmp.Option

		// mark this entry in the cache as being worked on - this allows recursive
		// types to compute successfully.
		resembleOptionCache[typ] = nil

		hasUnexported := false
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if !hasUnexported && !field.IsExported() {
				ret = append(ret, cmp.AllowUnexported(reflect.New(typ).Elem().Interface()))
				hasUnexported = true
			}
			ret = append(ret, extractAllowUnexportedFromLocked(field.Type)...)
		}

		// actually populate the entry now
		resembleOptionCache[typ] = ret

		return ret

	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Chan:
		// Chan is included here for completness, but I doubt that you can
		// cmp.Diff one of them with any manner of success.
		return extractAllowUnexportedFromLocked(typ.Elem())

	case reflect.Map:
		// note that key types can be `struct` so we need to potentially mark them,
		// too.
		return append(extractAllowUnexportedFromLocked(typ.Key()), extractAllowUnexportedFromLocked(typ.Elem())...)
	}

	// all other types don't need any special treatment
	return nil
}

// Resemble returns a comparison.Func which checks if the actual value 'resembles'
// `expected`, but implicitly compares unexported fields for compatibility with
// goconvey's ShouldResemble check.
//
// Deprecated: Use should.Match instead, which does not automatically
// add AllowUnexported(expected). should.Match also allows specifying your own
// auxilliary cmp.Options for more advanced interaction with cmp.Diff.
//
// Semblance is computed with "github.com/google/go-cmp/cmp", and this
// function automatically adds the following cmp.Options to match behavior of
// coconvey:
//   - "google.golang.org/protobuf/testing/protocmp".Transform()
//   - "github.com/google/go-cmp/cmp".AllowUnexported(expected) (if `expected`
//     has an underlying struct type after peeling off slices, pointers, etc.)
//
// It is recommended that you use should.Equal when comparing primitive types.
func Resemble[T any](expected T) comparison.Func[T] {
	cmpName := "should.Resemble"

	opts := extractAllowUnexportedFrom(reflect.TypeOf(expected))

	return func(actual T) *comparison.Failure {
		diff := typed.Diff(expected, actual, opts...)

		if diff == "" {
			return nil
		}

		return comparison.NewFailureBuilder(cmpName, expected).
			Actual(actual).WarnIfLong().
			Expected(expected).WarnIfLong().
			AddCmpDiff(diff).
			Failure
	}
}

// Match returns a comparison.Func which checks if the actual value matches
// `expected`.
//
// Semblance is computed with "github.com/google/go-cmp/cmp", and this
// function accepts additional cmp.Options to allow for handling of different
// types/fields/filtering proto Message semantics, etc.
//
// For convenience, `opts` implicitly includes:
//   - "google.golang.org/protobuf/testing/protocmp".Transform()
//
// This is done via the go.chromium.org/luci/common/testing/registry package,
// which also allows process-wide registration of additional default
// cmp.Options, should you need it.
//
// It is recommended that you use should.Equal when comparing primitive types.
func Match[T any](expected T, opts ...cmp.Option) comparison.Func[T] {
	cmpName := "should.Diff"

	return func(actual T) *comparison.Failure {
		diff := typed.Diff(expected, actual)

		if diff == "" {
			return nil
		}

		return comparison.NewFailureBuilder(cmpName, expected).
			Actual(actual).WarnIfLong().
			Expected(expected).WarnIfLong().
			AddCmpDiff(diff).
			Failure
	}
}
