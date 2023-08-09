package should

import (
	"fmt"
	"reflect"

	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/diff"
	"go.chromium.org/luci/common/testing/assert/result"
)

func getLen(cmpName string, anything any) int {
	defer func() {
		if recover() != nil {
			panic(fmt.Errorf("%s: %T does not support `len()`", cmpName, anything))
		}
	}()
	rval := reflect.ValueOf(anything)
	return rval.Len()
}

// HaveLength returns a Comparison which expects the value to have the given
// length.
//
// Supports all values which work with the `len()` builtin function.
//
// TODO: Improve this when there is a `Lengthable` type constraint.
func HaveLength(target int) assert.Comparison[any] {
	cmpName := "should.HaveLength"
	return func(actual any) *result.Failure {
		l := getLen(cmpName, actual)
		if l == target {
			return nil
		}

		return &result.Failure{
			Comparison: cmpName,
			Diff:       diff.Compute(l, target),
		}
	}
}

// BeEmpty is a Comparison which expects the value to have length 0.
//
// Supports all values which work with the `len()` builtin function.
//
// TODO: Improve this when there is a `Lengthable` type constraint.
func BeEmpty(actual any) *result.Failure {
	cmpName := "should.BeEmpty"
	l := getLen(cmpName, actual)
	if l == 0 {
		return nil
	}

	return &result.Failure{
		Comparison: cmpName,
		Diff:       diff.Compute(l, 0),
	}
}

// NotBeEmpty is a Comparison which expects the value to have a non-0
// length.
//
// Supports all values which work with the `len()` builtin function.
//
// TODO: Improve this when there is a `Lengthable` type constraint.
func NotBeEmpty(actual any) *result.Failure {
	cmpName := "should.NotBeEmpty"
	if getLen(cmpName, actual) != 0 {
		return nil
	}

	return &result.Failure{Comparison: cmpName}
}
