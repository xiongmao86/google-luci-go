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
	"testing"

	. "go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/assertimpl"
	"go.chromium.org/luci/common/testing/assert/should"
)

func TestAlmostEqual(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 100.0000000000000000000000001, should.AlmostEqual(100.0))
	ftb.MustPass()

	Assert(ftb, 121.0000000000000000000000001, should.AlmostEqual(100.0, 21.0))
	ftb.MustPass()

	// float64 default epsilon
	Assert(ftb, 100.00000000000001, should.AlmostEqual(100.0))
	ftb.MustFailWithLines(
		"should.AlmostEqual[float64]",
		"Because:", "1.4210854715202004e-14 off of target",
		"Expected:", "100 ± 2.220446049250313e-16",
	)
	ftb.Reset()

	// float32 default epsilon (note: float32 is substantially lower fidelity than
	// float64).
	Assert(ftb, float32(100.00001), should.AlmostEqual[float32](100.0))
	ftb.MustFailWithLines(
		"should.AlmostEqual[float32]",
		"Because:", "7.6293945e-06 off of target",
		"Expected:", "100 ± 1.1920929e-07",
	)
	ftb.Reset()

	Assert(ftb, 121.00000000000001, should.AlmostEqual(100.0, 21.0))
	ftb.MustFailWithLines(
		"should.AlmostEqual[float64]",
		"Because:", "21.000000000000014 off of target",
		"Expected:", "100 ± 21",
	)
	ftb.Reset()

	Assert(ftb, 100-21.00000000000001, should.AlmostEqual(100.0, 21.0))
	ftb.MustFailWithLines(
		"should.AlmostEqual[float64]",
		"Actual: 78.99999999999999",
		"Because:", "21.000000000000014 off of target",
		"Expected:", "100 ± 21",
	)
	ftb.Reset()

	Assert(ftb, float32(121.00001), should.AlmostEqual[float32](100.0, 21.0))
	ftb.MustFailWithLines(
		"should.AlmostEqual[float32]",
		"Because:", "21.000008 off of target",
		"Expected:", "100 ± 21",
	)
	ftb.Reset()

	// checking float32 w/ 64bit math is OK
	Assert(ftb, float32(121.00001), should.AlmostEqual(100.0, 21.0))
	ftb.MustFailWithLines(
		"should.AlmostEqual[float64]",
		"Because:", "21.00000762939453 off of target",
		"Expected:", "100 ± 21",
	)
	ftb.Reset()

	// checking float64 w/ 32bit math is NOT OK
	Assert(ftb, 121.00001, should.AlmostEqual[float32](100.0, 21.0))
	ftb.MustBeWrongType("float64", "float32")
	ftb.Reset()

	mustErrPanicLike(t, "should.AlmostEqual", func() {
		should.AlmostEqual(100.0, -21.0)
	})

	mustErrPanicLike(t, "should.AlmostEqual", func() {
		should.AlmostEqual(100.0, 21.0, 200.0)
	})
}
