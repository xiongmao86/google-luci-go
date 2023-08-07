package should

import (
	"fmt"
	"reflect"

	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/result"
)

func almostEqualComputeEpsilon[T ~float32 | ~float64](cmpName string, rtype reflect.Type, epsilon ...T) T {
	if len(epsilon) > 1 {
		panic(fmt.Errorf("%s: `epsilon` is a single optional value, got %d values", cmpName, len(epsilon)))
	}
	var ep T
	if len(epsilon) == 1 {
		ep = epsilon[0]
	} else {
		ep = 1.0 / (10.0 * (T(rtype.Bits()) / 2.0))
	}
	if ep < 0 {
		panic(fmt.Errorf("%s: `epsilon` is negative: %v", cmpName, ep))
	}

	return ep
}

func almostEqualCheck[T ~float32 | ~float64](actual, target, epsilon T) (delta T, inEpsilon bool) {
	delta = target - actual
	deltaAbs := delta
	if deltaAbs < 0 {
		deltaAbs = -deltaAbs
	}
	inEpsilon = deltaAbs < epsilon
	return
}

// AlmostEqual returns a Comparison which checks if a floating point value is
// within `|epsilon|` of `target`.
//
// By default, this uses `epsilon` of 1e-16 (for float32) and 1e-32 (for
// float64).
//
// You may optionally pass a (single, positive) explicit epsilon value.
func AlmostEqual[T float32 | float64](target T, epsilon ...T) assert.Comparison[T] {
	cmpName := "should.AlmostEqual"
	rtype := reflect.TypeOf(target)
	ep := almostEqualComputeEpsilon(cmpName, rtype, epsilon...)

	return func(actual T) *result.Failure {
		delta, inEpsilon := almostEqualCheck(actual, target, ep)
		if inEpsilon {
			return nil
		}

		return &result.Failure{
			Comparison:      cmpName,
			ComparisonTypes: rtype.Name(),
			Because:         fmt.Sprintf("Actual value was %f off of target.", delta),
			Expected:        result.Serialized(fmt.Sprintf("%f ± %f", target, ep)),
		}
	}
}
