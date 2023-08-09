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
	"fmt"
	"math"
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
		// This construction computes the equivalent of FLT_EPSILON for float32 or
		// float64 respectively. Note that we have to 'cast' the result of the
		// function, but in reality this will be a no-op cast in the compiled
		// output.
		if rtype.Bits() == 32 {
			ep = T(math.Nextafter32(1, 2) - 1)
		} else {
			ep = T(math.Nextafter(1, 2) - 1)
		}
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
// By default, this computes `epsilon` to be `math.Nextafter(1, 2) - 1` (or the
// 32 bit equivalent). This yields the next representable floating point value
// after `1` (effectively Float64frombits(Float64bits(x)+1)).
//
// You may optionally pass a (single, positive) explicit epsilon value.
func AlmostEqual[T ~float32 | ~float64](target T, epsilon ...T) assert.Comparison[T] {
	cmpName := "should.AlmostEqual"
	rtype := reflect.TypeOf(target)
	ep := almostEqualComputeEpsilon(cmpName, rtype, epsilon...)

	return func(actual T) (ret *result.Failure) {
		delta, inEpsilon := almostEqualCheck(actual, target, ep)
		if inEpsilon {
			return nil
		}

		return &result.Failure{
			Comparison:      cmpName,
			ComparisonTypes: rtype.Name(),
			Because:         fmt.Sprintf("Actual value was %f off of target.", delta),
			Expected:        result.Serialized(fmt.Sprintf("%v ± %v", target, ep)),
		}
	}
}
