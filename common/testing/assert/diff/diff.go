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

// Package diff exports a simple but useful wrapper around go-cmp.Diff which is
// used by comparisons such as should.Resemble, but can be useful to implement
// custom comparisons as well, and so is exported separately.
package diff

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/google/go-cmp/cmp"
)

// Compute computes a nice looking diff of an actual and expected value.
//
// If `actual` and `expected` are both simple, comparable, types, and have
// a reasonably short length (combined length < 70chars) this will return
// a single line in the form `actual != expected`.
//
// Otherwise, this will use github.com/google/go-cmp/cmp to generate a diff,
// passing it `opts`.
func Compute(actual, expected any, opts ...cmp.Option) (lines []string) {
	if useSimple(actual, expected) {
		lines = append(lines, fmt.Sprintf("%#v != %#v", actual, expected))
		return
	}

	difflines := strings.Split(cmp.Diff(actual, expected, opts...), "\n")
	if difflines[len(difflines)-1] == "" {
		difflines = difflines[:len(difflines)-1]
	}
	for _, diffline := range difflines {
		lines = append(lines, diffline)
	}
	return

}

// The combined length of actual and expected must be less than this to count as
// a short string pair.
const shortStringThreshold = 70

func useSimple(actual, expected any) bool {
	actualT := reflect.TypeOf(actual)
	expectedT := reflect.TypeOf(expected)
	if actualT == expectedT {
		if actualT.Comparable() && actualT.Kind() != reflect.Struct && actualT.Kind() != reflect.Pointer {
			switch actualT.Kind() {
			case reflect.String:
				actualV := reflect.ValueOf(actual)
				expectedV := reflect.ValueOf(expected)
				if (actualV.Len() + expectedV.Len()) < shortStringThreshold {
					return true
				}
			default:
				return true
			}
		}
	}
	return false
}
