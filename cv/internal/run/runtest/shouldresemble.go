// Copyright 2021 The LUCI Authors.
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

// Package runtest implements tests for working with Run Manager.
package runtest

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/cv/internal/run"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

var protoMessageType = reflect.TypeOf((*proto.Message)(nil)).Elem()
var reflectNil = reflect.ValueOf(nil)

// ShouldResembleRun compares 2 Runs.
func ShouldResembleRun(actual interface{}, expected ...interface{}) string {
	if len(expected) != 1 {
		return fmt.Sprintf("expected 1 value, got %d", len(expected))
	}
	exp := expected[0] // this may be nil
	a, ok := actual.(*run.Run)
	if !ok {
		return fmt.Sprintf("Wrong actual type %T, must be %T", actual, a)
	}
	if err := ShouldHaveSameTypeAs(actual, exp); err != "" {
		return err
	}
	b := exp.(*run.Run)
	switch {
	case a == nil && b == nil:
		return ""
	case a == nil && b != nil:
		return fmt.Sprintf("actual is nil, but not nil expected")
	case a != nil && b == nil:
		return fmt.Sprintf("actual is not nil, but nil expected")
	}

	buf := strings.Builder{}
	addDiff := func(parts ...string) {
		if buf.Len() != 0 {
			buf.WriteRune('\n')
		}
		for _, part := range parts {
			buf.WriteString(part)
		}
	}

	// Because ShouldResemble may hang when comparing protos,
	// first compare proto fields with ShouldResembleProto,
	// then compare the remaining fields with ShouldResemble.
	// Copy the *values* s.t. resetting proto fields to `nil` doesn't modify the
	// passed arguments.
	copyA, copyB := *a, *b
	vA, vB := reflect.ValueOf(&copyA).Elem(), reflect.ValueOf(&copyB).Elem()
	runType := reflect.TypeOf(copyA)
	for i := 0; i < runType.NumField(); i++ {
		So(vA.Field(i).CanInterface(), ShouldEqual, vB.Field(i).CanInterface())
		if !vA.Field(i).CanInterface() {
			// Skip private fields.
			continue
		}
		comparator := ShouldResemble
		if runType.Field(i).Type.Implements(protoMessageType) {
			comparator = ShouldResembleProto
		}
		if diff := comparator(vA.Field(i).Interface(), vB.Field(i).Interface()); diff != "" {
			// ShouldResemble may encode its response as JSON with "Message", "Actual",
			// "Expected", from which we want just "Message".
			out := map[string]interface{}{}
			if err := json.Unmarshal([]byte(diff), &out); err == nil {
				diff = out["Message"].(string)
			}
			addDiff(runType.Field(i).Name, ":\n", diff)
		}
	}
	return strings.TrimSuffix(buf.String(), " ")
}
