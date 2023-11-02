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

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	. "go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/assertimpl"
	"go.chromium.org/luci/common/testing/assert/should"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestShouldResemble(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 100, should.Resemble(100))
	ftb.MustPass()

	Assert(ftb, 100, should.Resemble(101))
	ftb.MustFailWithLines("should.Resemble", "100 != 101")
	ftb.Reset()

	Assert(ftb, &buildbucketpb.Build{Id: 12345},
		should.Resemble(&buildbucketpb.Build{Id: 12345}))
	ftb.MustPass()

	props, err := structpb.NewStruct(map[string]interface{}{
		"heyo": 100,
	})
	if err != nil {
		t.Fatal("could not make struct", err)
	}

	Assert(ftb, &buildbucketpb.Build{Id: 12345},
		should.Resemble(&buildbucketpb.Build{Id: 12345, Input: &buildbucketpb.Build_Input{
			Properties: props,
		}}))
	ftb.MustFailWithLines("should.Resemble[*buildbucketpb.Build] FAILED")
	ftb.Reset()

	Assert(ftb, 100, should.Resemble("hey"))
	ftb.MustBeWrongType("int", "string")
}

func TestShouldEqual(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 100, should.Equal(100))
	ftb.MustPass()

	Assert(ftb, 100, should.Equal(101))
	ftb.MustFailWithLines("should.Equal", "Actual: 100", "Expected: 101")
	ftb.Reset()

	Assert(ftb, byte(100), should.Equal(101))
	ftb.MustFailWithLines(
		"should.Equal[int]",
		"Type of actual does not match", "uint8")
}

func TestNotEqual(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 100, should.NotEqual(101))
	ftb.MustPass()

	Assert(ftb, 100, should.NotEqual(100))
	ftb.MustFailWithLines("should.NotEqual", "Value: 100")
	ftb.Reset()

	// still must match types
	Assert(ftb, byte(100), should.NotEqual(101))
	ftb.MustFailWithLines(
		"should.NotEqual[int]",
		"Type of actual does not match", "uint8")
}

func TestTruth(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 100, should.BeTrue)
	ftb.MustBeWrongType("int", "bool")
	ftb.Reset()

	Assert(ftb, false, should.BeTrue)
	ftb.MustFailWithLines("should.BeTrue")
	ftb.Reset()

	Assert(ftb, true, should.BeFalse)
	ftb.MustFailWithLines("should.BeFalse")
	ftb.Reset()

	Assert(ftb, true, should.BeTrue)
	ftb.MustPass()

	Assert(ftb, false, should.BeFalse)
	ftb.MustPass()
}

func TestShouldNotResemble(t *testing.T) {
	t.Parallel()

	if res := should.NotResemble(4)(4); res == nil {
		t.Error("result should have been nil but it wasn't")
	}
}
