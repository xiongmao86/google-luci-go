// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package testutils

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// ShouldEqualProto compares two protobuf messages and return the result.
func ShouldEqualProto(actual interface{}, expected ...interface{}) string {
	if message := need(1, expected); message != success {
		return message
	}

	x, ok := actual.(protoreflect.ProtoMessage)
	if !ok {
		return fmt.Sprintf("Actual is not a proto message: %s", actual)
	}
	y, ok := expected[0].(protoreflect.ProtoMessage)
	if !ok {
		return fmt.Sprintf("Expected is not a proto message: %s", expected[0])
	}

	if ok := proto.Equal(x, y); !ok {
		return fmt.Sprintf("Actual: %s\nExpected: %s", x, y)
	}

	return success
}

// From goconvey
const (
	success                = ""
	needExactValues        = "This assertion requires exactly %d comparison values (you provided %d)."
	needNonEmptyCollection = "This assertion requires at least 1 comparison value (you provided 0)."
	needFewerValues        = "This assertion allows %d or fewer comparison values (you provided %d)."
)

func need(needed int, expected []interface{}) string {
	if len(expected) != needed {
		return fmt.Sprintf(needExactValues, needed, len(expected))
	}
	return success
}
