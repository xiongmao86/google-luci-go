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

package assert

import (
	"strings"

	"go.chromium.org/luci/common/testing/assert/should"
)

func ExampleAssert() {
	// For the example we disable colorization to make the Output stable.
	defer disableColorization()()

	// NOTE: in a real test, you would use `*testing.T` or similar - not something
	// like FakeTB. This will also show filename:lineno in the Output below, but
	// this is omitted for this example.
	var t fakeTB

	Assert(t, 100, should.Equal(100)) // OK - no output
	Assert(t, 100, should.Equal(102)) // Fails!

	// Does not compile:
	// Assert(t, uint8(8), should.Equal(8))
	// Assert(t, 100, should.Equal("hello"))

	AssertL(t, 100, should.Equal(100))    // OK
	AssertL(t, uint8(8), should.Equal(8)) // OK, Compiles

	AssertL(t, 100, should.Equal(144))     // Fails!
	AssertL(t, 100, should.Equal("hello")) // Fails!

	// Long outputs automatically get diffed.
	veryLongA := strings.Repeat("X", 1000) + "arg" + strings.Repeat("X", 1000)
	veryLongB := strings.Repeat("X", 1000) + "B" + strings.Repeat("X", 1000)
	Assert(t, veryLongA, should.Equal(veryLongB))

	// Output:
	// should.Equal[int] FAILED
	//   Actual: 100
	//   Expected: 102
	// !!!FailNow!!!
	// should.Equal[int] FAILED
	//   Actual: 100
	//   Expected: 144
	// !!!FailNow!!!
	// builtin.LosslessConvertTo[string] FAILED
	// !!!FailNow!!!
	// should.Equal[string] FAILED
	//   Actual [verbose value len=2006 (pass -v to see)]
	//   Expected [verbose value len=2004 (pass -v to see)]
	//   Diff: <<EOF
	//   strings.Join({
	//   	... // 872 identical bytes
	//   	"XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX",
	//   	"XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX",
	// - 	"arg",
	// + 	"B",
	//   	"XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX",
	//   	"XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX",
	//   	... // 872 identical bytes
	//   }, "")
	// EOF
	// !!!FailNow!!!
}
