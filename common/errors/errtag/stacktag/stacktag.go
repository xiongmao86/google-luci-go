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

// Capture will capture and attach a debug stack to the error.
//
// If the error already contains a stack trace, this will be a no-op.
func Capture(err error, skipFrames int) error {
	if _, ok := Tag.Value(err); ok {
		return err
	}
	return Tag.ApplyValue(err, debugstack.Capture(skipFrames+1))
}
