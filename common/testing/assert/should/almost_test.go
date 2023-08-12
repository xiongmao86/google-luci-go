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

package should_test

import (
	// imports `Assert` and `Check` symbols
	. "go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/should"
)

func ExampleAlmostEqual() {
	tb, closer := fakeTestingTB()
	defer closer()

	// Passing
	Check(tb, 100.0, should.AlmostEqual(100.0))
	// implicit lossless float32 -> float64
	Check(tb, float32(100.0), should.AlmostEqual(100.0))
	Check(tb, 120.0, should.AlmostEqual(100.0, 21.0))

	// Failing
	Check(tb, 100.0, should.AlmostEqual(100.1))
	Check(tb, 120.0, should.AlmostEqual(100.0, 19.0))
	// float32 gets a larger default epsilon
	Check(tb, float32(120.0), should.AlmostEqual[float32](100.0))
	// no int->float conversion
	Check(tb, 100, should.AlmostEqual(100.0))

	// Output:
	//
	// Check #1 PASS
	// Check #2 PASS
	// Check #3 PASS
	// Check #4 should.AlmostEqual[float64] FAILED
	//   Because: Actual value was -0.100000 off of target.
	//   Actual: 100
	//   Expected: 100.1 ± 2.220446049250313e-16
	// Check #5 should.AlmostEqual[float64] FAILED
	//   Because: Actual value was 20.000000 off of target.
	//   Actual: 120
	//   Expected: 100 ± 19
	// Check #6 should.AlmostEqual[float32] FAILED
	//   Because: Actual value was 20.000000 off of target.
	//   Actual: 120
	//   Expected: 100 ± 1.1920929e-07
	// Check #7 builtin.LosslessConvertTo[float64] FAILED
	//   Because: Unable to convert `int`.
}

