// Copyright 2025 The LUCI Authors.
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

// Package stacktag implements an error tag (using
// go.chromium.org/luci/common/errors/errtag) which contains a debug stacktrace
// at the point where the error was first tagged.
package stacktag

import (
	"regexp"

	"go.chromium.org/luci/common/errors/errtag"
	"go.chromium.org/luci/common/runtime/debugstack"
)

// Tag holds a stacktrace as a string.
//
// If multiple stack traces are present in an error, the longest of the stack
// traces will be returned as the canonical value.
var Tag = errtag.MakeWithMerge("stacktag.Capture", "", func(values []*string) *string {
	picked := values[0]
	lPicked := len(*picked)
	for _, val := range values[1:] {
		if valLen := len(*val); valLen > lPicked {
			picked = val
			lPicked = valLen
		}
	}
	return picked
})

var initFuncPattern = regexp.MustCompile(`init(?:\.\d+)?`)

// Capture will capture and attach a debug stack to the error.
//
// If the error already contains a stack trace, this will be a no-op.
//
// As a special case, if the captured stack contains only one StackFrameKind
// whose FuncName is "init" or matches "init\.\d+.*", this will not apply a stack
// trace to the error. This condition happens when defining sentinel errors at
// the module level, or within an explicit `func init()` in a module:
//
//	var SentinelErr = errors.New("something")  // runs in "init"
//	var OtherSentinelErr error
//
//	func init() {  // will be a function named e.g. "init.0"
//	  OtherSentinelErr = errors.New("something")
//	}
func Capture(err error, skipFrames int) error {
	if err == nil {
		return nil
	}
	if _, ok := Tag.Value(err); ok {
		return err
	}
	captured := debugstack.Capture(skipFrames + 1)
	match := false
	for _, frame := range captured {
		if frame.Kind == debugstack.StackFrameKind {
			if match { // found second StackFrameKind frame, bail
				match = false
				break
			}
			if initFuncPattern.MatchString(frame.FuncName) {
				match = true
				// so far so good, keep looping to see if there are more
				// StackFrameKind's.
			} else {
				// doesn't match the pattern give up immediately.
				match = false
				break
			}
		}
	}
	if match {
		return err
	}
	return Tag.ApplyValue(err, captured.String())
}
