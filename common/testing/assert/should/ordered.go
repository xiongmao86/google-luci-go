package should

import (
	"fmt"
	"reflect"

	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/result"
	"golang.org/x/exp/constraints"
)

// TODO(iannucci): these implementations are all extremely similar; consider
// doing a bit of codegen to avoid copy/paste errors.

// BeBetween returns a Comparison which checks if an ordered value sorts between
// a lower and upper bound.
func BeBetween[T constraints.Ordered](lower, upper T) assert.Comparison[T] {
	cmpName := "should.BeBetween"
	rtype := reflect.TypeOf(lower)

	if lower > upper {
		panic(fmt.Errorf("%s: `lower` is larger than `upper`", cmpName))
	}

	return func(actual T) *result.Failure {
		if actual <= lower {
			return &result.Failure{
				Comparison:      cmpName,
				ComparisonTypes: rtype.Name(),
				Because:         "Actual value was too low.",
				Expected:        result.Serialized(fmt.Sprintf("> %#v", lower)),
			}
		}
		if actual >= upper {
			return &result.Failure{
				Comparison:      cmpName,
				ComparisonTypes: rtype.Name(),
				Because:         "Actual value was too high.",
				Expected:        result.Serialized(fmt.Sprintf("< %#v", upper)),
			}
		}

		return nil
	}
}

// BeBetweenOrEqual returns a Comparison which checks if an ordered value sorts between
// (or equal to) a lower and upper bound.
func BeBetweenOrEqual[T constraints.Ordered](lower, upper T) assert.Comparison[T] {
	cmpName := "should.BeBetweenOrEqual"
	rtype := reflect.TypeOf(lower)

	if lower > upper {
		panic(fmt.Errorf("%s: `lower` is larger than `upper`", cmpName))
	}

	return func(actual T) *result.Failure {
		if actual < lower {
			return &result.Failure{
				Comparison:      cmpName,
				ComparisonTypes: rtype.Name(),
				Because:         "Actual value was too low.",
				Expected:        result.Serialized(fmt.Sprintf(">= %#v", lower)),
			}
		}
		if actual > upper {
			return &result.Failure{
				Comparison:      cmpName,
				ComparisonTypes: rtype.Name(),
				Because:         "Actual value was too high.",
				Expected:        result.Serialized(fmt.Sprintf("<= %#v", upper)),
			}
		}

		return nil
	}
}

// BeLessThan returns a Comparison which checks if an ordered value sorts between
// (or equal to) a lower and upper bound.
func BeLessThan[T constraints.Ordered](upper T) assert.Comparison[T] {
	cmpName := "should.BeLessThan"
	rtype := reflect.TypeOf(upper)
	return func(actual T) *result.Failure {
		if actual < upper {
			return nil
		}

		return &result.Failure{
			Comparison:      cmpName,
			ComparisonTypes: rtype.Name(),
			Because:         "Actual value was too high.",
			Expected:        result.Serialized(fmt.Sprintf("<= %#v", upper)),
		}
	}
}

// BeLessThanOrEqual returns a Comparison which checks if an ordered value sorts between
// (or equal to) a lower and upper bound.
func BeLessThanOrEqual[T constraints.Ordered](upper T) assert.Comparison[T] {
	cmpName := "should.BeLessThanOrEqual"
	rtype := reflect.TypeOf(upper)
	return func(actual T) *result.Failure {
		if actual <= upper {
			return nil
		}

		return &result.Failure{
			Comparison:      cmpName,
			ComparisonTypes: rtype.Name(),
			Because:         "Actual value was too high.",
			Expected:        result.Serialized(fmt.Sprintf("<= %#v", upper)),
		}
	}
}

// BeGreaterThan returns a Comparison which checks if an ordered value is
// greater than a lower bound.
func BeGreaterThan[T constraints.Ordered](lower T) assert.Comparison[T] {
	cmpName := "should.BeGreaterThan"
	rtype := reflect.TypeOf(lower)
	return func(actual T) *result.Failure {
		if actual > lower {
			return nil
		}
		return &result.Failure{
			Comparison:      cmpName,
			ComparisonTypes: rtype.Name(),
			Because:         "Actual value was too low.",
			Expected:        result.Serialized(fmt.Sprintf(">= %#v", lower)),
		}
	}
}

// BeGreaterThanOrEqual returns a Comparison which checks if an ordered value sorts between
// (or equal to) a lower and upper bound.
func BeGreaterThanOrEqual[T constraints.Ordered](upper T) assert.Comparison[T] {
	cmpName := "should.BeGreaterThanOrEqual"
	rtype := reflect.TypeOf(upper)
	return func(actual T) *result.Failure {
		if actual >= upper {
			return nil
		}
		return &result.Failure{
			Comparison:      cmpName,
			ComparisonTypes: rtype.Name(),
			Because:         "Actual value was too low.",
			Expected:        result.Serialized(fmt.Sprintf("<= %#v", upper)),
		}
	}
}
