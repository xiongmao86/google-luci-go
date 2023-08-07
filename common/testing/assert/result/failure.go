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
	"fmt"
	"reflect"
	"strings"

	"github.com/google/go-cmp/cmp"
)

// Serialized is a string type for Expected which indicates that the Expected
// value is already in a serialized format and should be displayed verbatim.
type Serialized string

// UntypedNil is a value that can be used for Failure.Expected to indicate that
// untyped nil was literally the expected value.
const UntypedNil = Serialized("nil")

// Failure is the data returned from an assert.Comparison.
//
// The only strictly-required field in FailedComparison. When assert renders the
// result.Failure struct, it will include the filename and line number
type Failure struct {
	// (Required) Name of the comparison function which failed.
	//
	// Failure to populate this field will have the Failure render with
	// "<UNKNOWN COMPARISON>".
	Comparison string

	// (Optional) Should be the type arguments to the comparion function which produced this
	// Failure (if any).
	ComparisonTypes string

	// (Optional) Because is a descriptive message of what went wrong.
	//
	// If this includes newlines, it's displayed as a multi line block.
	//
	// # Single line
	//
	//	Failure {
	//	  Comparison: "should.Work",
	//	  Because: "The blarg was out of alignment",
	//	}
	//
	// will yield
	//
	//	should.Work FAILED
	//	  Because: The blarg was out of alignment
	//
	// # Multi line
	//
	//	Failure {
	//	  Comparison: "should.Work",
	//	  Because: "The blarg was\nout of alignment",
	//	}
	//
	// will yield
	//
	//	should.Work FAILED
	//	  Because:
	//	  | The blarg was
	//	  | out of alignment
	Because string

	// (Optional) By default, Result will render the `actual` value using Go's
	// built-in %#v format directive. If your comparison would like a different
	// display for Actual, you can set it here in serialized form.
	//
	// To entirely suppress the display of the Actual field, supply
	// `&Serialized("")`.
	Actual *Serialized

	// (Optional) Expected is the serialization of the expected value (if any).
	//
	// This will be rendered with Go's %#v formatting verb, unless this is the
	// type `Serialized` from this package, in which case it will be rendered
	// verbatim.
	Expected any

	// (Optional) Diff, if specified, is either a single or multi-line difference
	// between Actual and Expected.
	Diff []string
}

// ComputeDiff computes a nice looking diff of an actual and expected value.
//
// If `actual` and `expected` are both simple, comparable, types, and have
// a reasonably short length (combined length < 70chars) this will return
// a single line in the form `actual != expected`.
//
// Otherwise, this will use github.com/google/go-cmp/cmp to generate a diff,
// passing it `opts`.
func ComputeDiff(actual, expected any, opts ...cmp.Option) (lines []string) {
	if useSimpleDiff(actual, expected) {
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

func useSimpleDiff(actual, expected any) bool {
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

func blockLines(prefix, title string, lines []string) (ret []string) {
	if len(lines) == 1 {
		return []string{fmt.Sprintf("%s%s: %s", prefix, title, lines[0])}
	}
	ret = make([]string, 0, len(lines)+1)
	ret = append(ret, fmt.Sprintf("%s%s", prefix, title))
	for _, line := range lines {
		ret = append(ret, fmt.Sprintf("%s| %s", prefix, line))
	}
	return
}

// Render returns a sequence of lines representing this failure.
//
// If called on `nil`, returns `nil`.
func (a *Failure) Render(actual any) (lines []string) {
	if a == nil {
		return
	}

	comparison := a.Comparison
	if comparison == "" {
		comparison = "<UNKNOWN COMPARISON>"
	}
	if a.ComparisonTypes != "" {
		lines = append(lines, fmt.Sprintf("%s[%s] FAILED", comparison, a.ComparisonTypes))
	} else {
		lines = append(lines, fmt.Sprintf("%s FAILED", comparison))
	}

	if a.Because != "" {
		lines = append(lines, blockLines("  ", "Because", strings.Split(a.Because, "\n"))...)
	}

	if a.Actual != nil {
		actualStr := *a.Actual
		if actualStr != "" {
			lines = append(lines, blockLines("  ", "Actual", strings.Split(string(actualStr), "\n"))...)
		}
	} else {
		lines = append(lines, fmt.Sprintf("  Actual: %#v", actual))
	}

	if a.Expected != nil {
		switch x := a.Expected.(type) {
		case Serialized:
			lines = append(lines, blockLines("  ", "Expected", strings.Split(string(x), "\n"))...)
		default:
			lines = append(lines, fmt.Sprintf("  Expected: %#v", a.Expected))
		}
	}

	if diff := a.Diff; len(diff) > 0 {
		lines = append(lines, blockLines("  ", "Diff", diff)...)
	}

	return
}
