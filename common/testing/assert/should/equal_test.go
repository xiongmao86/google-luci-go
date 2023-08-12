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
	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	. "go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/should"
)

func ExampleEqual() {
	tb, closer := fakeTestingTB()
	defer closer()

	// Passing
	Check(tb, 100.0, should.Equal(100.0))
	(Check(tb, "hello", should.Equal("hello")))
	i := 42
	Check(tb, &i, should.Equal(&i))

	// Failing
	Check(tb, "100", should.Equal(100))
	x := 42
	Check(tb, &i, should.Equal(&x))
	Check(tb, 120.0, should.Equal(100.0))
	Check(tb, float32(120.0), should.Equal[float32](100.0))
	Check(tb, float32(100.0), should.Equal(100.0))

	// custom types must match
	type myString string
	Check(tb, myString("hello"), should.Equal("hello"))

	// Output:
	// Check #1 PASS
	// Check #2 PASS
	// Check #3 PASS
	// Check #4 should.Equal[int] FAILED
	//   Because: Type of actual does not match (is `string`)
	// Check #5 should.Equal[*int] FAILED
	//   Actual: (*int)(0xc000000001)
	//   Expected: (*int)(0xc000000002)
	// Check #6 should.Equal[float64] FAILED
	//   Actual: 120
	//   Expected: 100
	// Check #7 should.Equal[float32] FAILED
	//   Actual: 120
	//   Expected: 100
	// Check #8 should.Equal[float64] FAILED
	//   Because: Type of actual does not match (is `float32`)
	// Check #9 should.Equal[string] FAILED
	//   Because: Type of actual does not match (is `should_test.myString`)
}

func ExampleNotEqual() {
	tb, closer := fakeTestingTB()
	defer closer()

	// Passing
	Check(tb, 120.0, should.NotEqual(100.0))
	Check(tb, "hello", should.NotEqual("olleh"))

	// Failing
	Check(tb, 100.0, should.NotEqual(100.0))
	Check(tb, "100", should.NotEqual(100))
	Check(tb, float32(120.0), should.NotEqual[float32](100.0))
	Check(tb, float32(100.0), should.NotEqual(100.0))

	// custom types must match
	type myString string
	Check(tb, myString("hello"), should.NotEqual("hello"))

	// Output:
	// Check #1 PASS
	// Check #2 PASS
	// Check #3 should.NotEqual[float64] FAILED
	//   Actual: 100
	// Check #4 should.NotEqual[int] FAILED
	//   Because: Type of actual does not match (is `string`)
	// Check #5 PASS
	// Check #6 should.NotEqual[float64] FAILED
	//   Because: Type of actual does not match (is `float32`)
	// Check #7 should.NotEqual[string] FAILED
	//   Because: Type of actual does not match (is `should_test.myString`)
}

func ExampleBeTrue() {
	tb, closer := fakeTestingTB()
	defer closer()

	// Passing
	Check(tb, true, should.BeTrue)

	// Failing
	Check(tb, false, should.BeTrue)
	Check(tb, 100, should.BeTrue)

	// Output:
	// Check #1 PASS
	// Check #2 should.BeTrue FAILED
	// Check #3 builtin.LosslessConvertTo[bool] FAILED
	//   Because: Unable to convert `int`.
}

func ExampleBeFalse() {
	tb, closer := fakeTestingTB()
	defer closer()

	// Passing
	Check(tb, false, should.BeFalse)

	// Failing
	Check(tb, true, should.BeFalse)
	Check(tb, 100, should.BeFalse)

	// Output:
	// Check #1 PASS
	// Check #2 should.BeFalse FAILED
	// Check #3 builtin.LosslessConvertTo[bool] FAILED
	//   Because: Unable to convert `int`.
}

func ExampleResemble() {
	tb, closer := fakeTestingTB()
	defer closer()

	// Passing
	Check(tb, false, should.Resemble(false))
	Check(tb, int8(100), should.Resemble(100))
	type myString string
	Check(tb, myString("hello"), should.Resemble("hello"))
	Check(tb, &buildbucketpb.Build{Id: 12345}, should.Resemble(
		&buildbucketpb.Build{Id: 12345}))

	// Failing
	Check(tb, false, should.Resemble(true))
	Check(tb, int8(100), should.Resemble(100.0))
	Check(tb, myString("hello"), should.Resemble("norp"))
	Check(tb, &buildbucketpb.Build{Id: 12345}, should.Resemble(
		&buildbucketpb.Build{Id: 12345, CreatedBy: "nerp@example.com"}))

	// Output:
	// Check #1 PASS
	// Check #2 PASS
	// Check #3 PASS
	// Check #4 PASS
	// Check #5 should.Resemble[bool] FAILED
	//   Diff (actual != expected): false != true
	// Check #6 builtin.LosslessConvertTo[float64] FAILED
	//   Because: Unable to convert `int8`.
	// Check #7 should.Resemble[string] FAILED
	//   Diff (actual != expected): "hello" != "norp"
	// Check #8 should.Resemble[*buildbucketpb.Build] FAILED
	//   Diff (-actual, +expected):
	//   |   (*buildbucketpb.Build)(Inverse(protocmp.Transform, protocmp.Message{
	//   |   	"@type":      s"buildbucket.v2.Build",
	//   | + 	"created_by": string("nerp@example.com"),
	//   |   	"id":         int64(12345),
	//   |   }))
}
