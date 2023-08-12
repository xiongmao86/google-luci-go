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

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/google/go-cmp/cmp"
)

// Diff computes a nice looking diff of an actual and expected value, if
// they differ (otherwise this does nothing to the returned Result).
//
// Returns the same *Result that it was called on.
//
// If `actual` and `expected` are both simple, comparable, types, and have
// a reasonably short length (combined length < 70chars) this will populate Diff
// and DiffHint with a single line in the form `actual != expected`.
//
// Otherwise, this will use github.com/google/go-cmp/cmp to generate a diff,
// passing it `opts`, and will populate DiffHint with "-actual, +expected".
func (r *Result) Diff(actual, expected any, opts ...cmp.Option) *Result {
	return r.SetRawDiff(ComputeDiff(actual, expected, opts...))
}

// SetRawDiff is an advanced method which consumes the result of ComputeDiff.
//
// If lines is empty, this clears the diff in this Result.
//
// Otherwise, if `simple` is true, this expects lines[0] and lines[1] to be
// left/right, respectively, to be the corresponding sides of a simple diff.
//
// If `simple` is false, lines are taken as verbatim diff content.
//
// Returns this same Result for chaining.
func (r *Result) SetRawDiff(lines []string, simple bool) (ret *Result) {
	r.checkOK()
	ret = r

	if len(lines) == 0 { // equal
		r.diff = nil
		r.simpleDiffLeft = ""
		r.simpleDiffRight = ""
		return
	}

	if simple {
		r.simpleDiffLeft = lines[0]
		if r.simpleDiffOperator == "" {
			r.simpleDiffOperator = "!="
		}
		r.simpleDiffRight = lines[1]
	} else {
		r.diff = lines
		if r.diff[len(r.diff)-1] == "" {
			r.diff = r.diff[:len(r.diff)-1]
		}
	}

	if r.diffLeftLabel == "" {
		r.diffLeftLabel = "actual"
	}
	if r.diffRightLabel == "" {
		r.diffRightLabel = "expected"
	}

	return
}

// ComputeDiff will compute a diff of `actual` and `expected`, using the same
// algorithm that Result.Diff uses.
//
// This can return:
//   - nil, <anything>     - `actual` and `expected` are equal
//   - [left, right], true - this is a simple diff, and left != right.
//   - [...], false        - this is a complex diff, and left != right.
//
// This is mostly useful for `should.Resemble`, which calculates the diff,
// and then, if the diff is not empty, generates a Result and sets this with
// SetRawDiff().
func ComputeDiff(actual, expected any, opts ...cmp.Option) (diff []string, simple bool) {
	equal, simple := useSimple(actual, expected)
	if equal {
		return
	}
	if simple {
		diff = []string{
			fmt.Sprintf("%#v", actual),
			fmt.Sprintf("%#v", expected),
		}
		return
	}

	difflines := strings.Split(cmp.Diff(actual, expected, opts...), "\n")
	if len(difflines) == 0 {
		return
	}

	diff = difflines
	if diff[len(diff)-1] == "" {
		diff = diff[:len(diff)-1]
	}

	return
}

// DiffHintNames allows you to override the left/right labels for the diff hint
// (e.g. `(actual != expected)` or `(-actual, +expected)`), and optionally
// override the operator for simple diffs (e.g. the `!=`).
//
// If left, right or operator are empty strings, they will be replaced with the
// default values "actual", "expected" and "!=" respectively.
func (r *Result) DiffHintNames(left, right string, operator ...string) *Result {
	r.checkOK()

	if left == "" {
		left = "actual"
	}
	if right == "" {
		right = "expected"
	}
	simpleOp := "!="
	if len(operator) == 1 {
		simpleOp = operator[0]
	} else if len(operator) > 1 {
		panic(errors.New("Result.DiffHintNames: cannot provide more than one `operator`"))
	}

	r.diffLeftLabel = left
	r.diffRightLabel = right
	r.simpleDiffOperator = simpleOp
	return r
}

// The combined length of actual and expected must be less than this to count as
// a short string pair.
const shortStringThreshold = 60

func useSimple(actual, expected any) (equal, useSimple bool) {
	actualT := reflect.TypeOf(actual)
	expectedT := reflect.TypeOf(expected)
	if actualT == expectedT {
		// struct and pointer are comparable, but we want go-cmp to handle those
		if actualT.Kind() != reflect.Struct && actualT.Kind() != reflect.Pointer {
			// Only want to use simple diff if the values are both comparable.
			actualV := reflect.ValueOf(actual)
			expectedV := reflect.ValueOf(expected)
			equal = actualV.Equal(expectedV)
			if actualV.Comparable() && expectedV.Comparable() {
				switch actualT.Kind() {
				case reflect.String:
					if (actualV.Len() + expectedV.Len()) < shortStringThreshold {
						useSimple = true
					}
				default:
					useSimple = true
				}
			}
		}
	}
	return
}
