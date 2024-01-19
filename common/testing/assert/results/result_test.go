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

package results

import (
	"reflect"
	"testing"

	"github.com/google/go-cmp/cmp"

	"go.chromium.org/luci/common/testing/typed"
)

func TestNewFailedResult(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		cmpName  string
		cmpTypes []reflect.Type
		out      *Result
		panics   bool
	}{
		{
			name:     "empty",
			cmpName:  "",
			cmpTypes: nil,
			out:      nil,
			panics:   true,
		},
		{
			name:    "single int",
			cmpName: "comparison",
			cmpTypes: []reflect.Type{
				reflect.TypeOf([]int{2}).Elem(),
			},
			out: &Result{
				constructedCorrectly: true,
				comparisonName:       "comparison[int]",
			},
			panics: false,
		},
		{
			name:    "three ints",
			cmpName: "comparison",
			cmpTypes: []reflect.Type{
				reflect.TypeOf([]int{2}).Elem(),
				reflect.TypeOf([]int{2}).Elem(),
				reflect.TypeOf([]int{2}).Elem(),
			},
			out: &Result{
				constructedCorrectly: true,
				comparisonName:       "comparison[int, int, int]",
			},
			panics: false,
		},
	}

	for _, tt := range cases {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got *Result
			ok, exn := catch(func() {
				got = NewFailedResult(tt.cmpName, tt.cmpTypes...)
			})

			if diff := typed.Diff(got, tt.out, cmp.AllowUnexported(Result{})); diff != "" {
				t.Errorf("unexpected diff (-want +got): %s", diff)
			}

			if diff := typed.Diff(!ok, tt.panics); diff != "" {
				t.Errorf("unexpected diff (-want +got): %s", diff)
				if !ok {
					t.Errorf("panic message: %s", exn.(string))
				}
			}
		})
	}
}

func catch(f func()) (ok bool, exn interface{}) {
	defer func() {
		exn = recover()
	}()
	f()
	ok = true
	return
}
