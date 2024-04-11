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
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"go.chromium.org/luci/common/errors"
)

var (
	buildIDPattern             = "[0-9]{1,19}"
	stepInstructionNamePattern = fmt.Sprintf("builds/(%s)/steps/([^/]+)/([0-9]+)", buildIDPattern)
	stepInstructionNameRe      = regexpf("^%s$", stepInstructionNamePattern)
	testInstructionNamePattern = fmt.Sprintf("builds/(%s)/invocations/(%s)/tests/([^/]+)/results/(%s)", buildIDPattern, invocationIDPattern, resultIDPattern)
	testInstructionNameRe      = regexpf("^%s$", testInstructionNamePattern)
)

func IsStepInstructionName(name string) bool {
	return strings.Contains(name, "/steps/")
}

// ParseStepInstructionName extracts the buildID, step name, and step index.
func ParseStepInstructionName(name string) (buildID int64, stepName string, stepIndex int64, err error) {
	if name == "" {
		return 0, "", 0, unspecified()
	}

	m := stepInstructionNameRe.FindStringSubmatch(name)
	if m == nil {
		return 0, "", 0, doesNotMatch(stepInstructionNameRe)
	}

	buildID, err = strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, "", 0, errors.Annotate(err, "buildID").Err()
	}
	stepName, err = url.PathUnescape(m[2])
	if err != nil {
		return 0, "", 0, errors.Annotate(err, "step name").Err()
	}
	stepIndex, err = strconv.ParseInt(m[3], 10, 64)
	if err != nil {
		return 0, "", 0, errors.Annotate(err, "step index").Err()
	}
	return buildID, stepName, stepIndex, nil
}

// ParseTestInstructionName extracts the buildbucketID, invocationID, testID and resultID.
func ParseTestInstructionName(name string) (buildID int64, invID, testID, resultID string, err error) {
	if name == "" {
		return 0, "", "", "", unspecified()
	}

	m := testInstructionNameRe.FindStringSubmatch(name)
	if m == nil {
		return 0, "", "", "", doesNotMatch(testInstructionNameRe)
	}

	buildID, err = strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, "", "", "", errors.Annotate(err, "buildID").Err()
	}
	invID = m[2]
	resultID = m[4]
	testID, err = url.PathUnescape(m[3])
	if err != nil {
		return 0, "", "", "", errors.Annotate(err, "test id").Err()
	}
	err = ValidateTestID(testID)
	if err != nil {
		return 0, "", "", "", errors.Annotate(err, "validate test id").Err()
	}
	return buildID, invID, testID, resultID, nil
}
