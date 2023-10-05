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

func TestContainKey(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, map[string]int{"key": 1}, should.ContainKey("key"))
	ftb.MustPass()

	Assert(ftb, map[string]int{"key": 1}, should.ContainKey("notkey"))
	ftb.MustFailWithLines("should.ContainKey", `Expected: "notkey"`)
	ftb.Reset()

	Assert(ftb, map[string]int{"key": 1}, should.ContainKey(10))
	ftb.MustFailWithLines(
		"should.ContainKey",
		"map's key type (string)",
		"not convertable to int",
	)
	ftb.Reset()

	Assert(ftb, "100", should.ContainKey(10))
	ftb.MustFailWithLines(
		"should.ContainKey",
		"is not a map",
	)
	ftb.Reset()
}

func TestNotContainKey(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, map[string]int{"key": 1}, should.NotContainKey("notkey"))
	ftb.MustPass()

	Assert(ftb, map[string]int{"key": 1}, should.NotContainKey("key"))
	ftb.MustFailWithLines("should.NotContainKey", `Bad key: "key"`)
	ftb.Reset()

	Assert(ftb, map[string]int{"key": 1}, should.NotContainKey(10))
	ftb.MustFailWithLines(
		"should.NotContainKey",
		"map's key type (string)",
		"not convertable to int",
	)
	ftb.Reset()

	Assert(ftb, "100", should.NotContainKey(10))
	ftb.MustFailWithLines(
		"should.NotContainKey",
		"is not a map",
	)
	ftb.Reset()
}
