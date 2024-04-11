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

package pbutil

import (
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestParseStepInstructionName(t *testing.T) {
	t.Parallel()
	Convey("Parse Step Instruction Name", t, func() {
		Convey("Empty", func() {
			_, _, _, err := ParseStepInstructionName("")
			So(err, ShouldErrLike, "unspecified")
		})

		Convey("Wrong format", func() {
			_, _, _, err := ParseStepInstructionName("abcxyz")
			So(err, ShouldErrLike, "does not match")
		})

		Convey("Succeed", func() {
			buildID, stepName, stepIndex, err := ParseStepInstructionName("builds/12345/steps/step name/1")
			So(err, ShouldBeNil)
			So(buildID, ShouldEqual, 12345)
			So(stepName, ShouldEqual, "step name")
			So(stepIndex, ShouldEqual, 1)
		})

		Convey("Nested step", func() {
			buildID, stepName, stepIndex, err := ParseStepInstructionName("builds/12345/steps/parent step|child step/1")
			So(err, ShouldBeNil)
			So(buildID, ShouldEqual, 12345)
			So(stepName, ShouldEqual, "parent step|child step")
			So(stepIndex, ShouldEqual, 1)
		})

		Convey("Step with slash", func() {
			buildID, stepName, stepIndex, err := ParseStepInstructionName("builds/12345/steps/step%2Fname/1")
			So(err, ShouldBeNil)
			So(buildID, ShouldEqual, 12345)
			So(stepName, ShouldEqual, "step/name")
			So(stepIndex, ShouldEqual, 1)
		})
	})
}

func TestParseTestInstructionName(t *testing.T) {
	t.Parallel()
	Convey("Parse Test Instruction Name", t, func() {
		Convey("Empty", func() {
			_, _, _, _, err := ParseTestInstructionName("")
			So(err, ShouldErrLike, "unspecified")
		})

		Convey("Wrong format", func() {
			_, _, _, _, err := ParseTestInstructionName("abcxyz")
			So(err, ShouldErrLike, "does not match")
		})

		Convey("Succeed", func() {
			buildID, invID, testID, resultID, err := ParseTestInstructionName("builds/12345/invocations/inv/tests/test/results/result")
			So(err, ShouldBeNil)
			So(buildID, ShouldEqual, 12345)
			So(invID, ShouldEqual, "inv")
			So(testID, ShouldEqual, "test")
			So(resultID, ShouldEqual, "result")
		})

		Convey("Test with slash", func() {
			buildID, invID, testID, resultID, err := ParseTestInstructionName("builds/12345/invocations/inv/tests/my:%2Ftest/results/result")
			So(err, ShouldBeNil)
			So(buildID, ShouldEqual, 12345)
			So(invID, ShouldEqual, "inv")
			So(testID, ShouldEqual, "my:/test")
			So(resultID, ShouldEqual, "result")
		})
	})
}

func TestIsStepInstructionName(t *testing.T) {
	t.Parallel()
	Convey("Is Step instruction name", t, func() {
		So(IsStepInstructionName("builds/12345/steps/step name/1"), ShouldBeTrue)
		So(IsStepInstructionName("builds/12345/invocations/inv/tests/test/results/result"), ShouldBeFalse)
	})
}
