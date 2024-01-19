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
	"fmt"
	"reflect"
	"strings"
)

// Result is the data returned from a [Comparison].
//
// Create one with [NewResult], and use its various methods to add information
// about the failed comparison to it.
type Result struct {
	// constructedCorrectly is set to true precisely when
	// the result type was created via NewResult or a ResultBuilder.
	constructedCorrectly bool

	// ok is set to true when the Result represents some kind of success.
	// It is set to false otherwise.
	ok bool

	// comparisonName is the name of the comparison set by [NewResult] or
	// [Result.ResetName].
	//
	// This must always be set, and [Result.checkOK] will ensure that this is not
	// empty.
	comparisonName string

	// The field values to include in the output.
	//
	// This may have any number of entries, including zero.
	values []value

	// diff is the difference between the expected and the actual.
	diff Differ

	// simple diff renders on a single line like "$left $op $right"
	//
	// By default, simpleDiffOperator is set to "!="
	simpleDiffLeft     string
	simpleDiffOperator string
	simpleDiffRight    string

	// diff labels affect how the diff "hint" is rendered.
	//
	// - diff       -> "-$diffLeftLabel, +$diffRightLabel"
	// - simpleDiff -> "$diffLeftLabel $simpleDiffOperator $diffRightLabel"
	//
	// By default when using Diff(), these are set to "actual" and "expected",
	// respectively.
	diffLeftLabel  string
	diffRightLabel string
}

// NewFailedResult returns a [*Result] with its name set to "$cmpName[$cmpTypes]",
// where the cmpTypes are joined with ", ". If there are no cmpTypes, then the
// brackets are omitted entirely.
//
// NOTE: Due to the way that Go reflection works, to capture types which are
// interfaces or COULD be interfaces (e.g. if they are a generic type which
// could be satisfied by an interface type) you need to do:
//
//	var err error   // err is an interface type
//	typ := reflect.TypeOf(&err).Elem() -> "error"
//	// NOT: typ := reflect.TypeOf(err) -> "nil"
//
// This will panic if cmpName is empty.
func NewFailedResult(cmpName string, cmpTypes ...reflect.Type) *Result {
	ret := &Result{}
	unsafelyResetName(ret, cmpName, cmpTypes...)
	mustBeFailedResult(ret)
	return ret
}

var anyType = reflect.TypeOf([]any{}).Elem()

// mustBeFailedResult checks that a result is in a failed state.
func mustBeFailedResult(r *Result) {
	if r == nil {
		panic("internal error in .../testing/assert/results/result.go: result cannot be nil")
	}
	if !r.constructedCorrectly {
		panic("internal error in .../testing/assert/results/result.go: result value was constructed through unsupported API")
	}
	if r.ok {
		panic("internal error in .../testing/assert/results/result.go: result does not represent a failed state")
	}
}

// unsafelyResetName resets the name and types of a result.
func unsafelyResetName(r *Result, cmpName string, cmpTypes ...reflect.Type) {
	if cmpName == "" {
		panic("internal error in .../testing/assert/results/result.go: comparison name cannot be empty")
	}
	r.constructedCorrectly = true
	r.comparisonName = makeComparisonName(cmpName, cmpTypes...)
}

// makeComparisonName makes the name that we display to the use for a comparison taking one or more types.
func makeComparisonName(cmpName string, cmpTypes ...reflect.Type) string {
	if len(cmpTypes) == 0 {
		return cmpName
	}
	typeNames := make([]string, len(cmpTypes))
	for i, typ := range cmpTypes {
		switch {
		case typ == nil:
			typeNames[i] = "nil"
		case typ == anyType:
			typeNames[i] = "any"
		default:
			typeNames[i] = typ.String()
		}
	}
	return fmt.Sprintf("%s[%s]", cmpName, strings.Join(typeNames, ", "))
}
