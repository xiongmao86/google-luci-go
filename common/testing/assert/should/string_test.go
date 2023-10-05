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

func TestContainSubstring(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, "hello", should.ContainSubstring("lo"))
	ftb.MustPass()

	Assert(ftb, "nerp", should.ContainSubstring("lo"))
	ftb.MustFailWithLines("should.ContainSubstring")
	ftb.Reset()

	Assert(ftb, 19, should.ContainSubstring("lo"))
	ftb.MustBeWrongType("int", "string")
	ftb.Reset()
}

func TestNotContainSubstring(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, "hello", should.NotContainSubstring("nerp"))
	ftb.MustPass()

	Assert(ftb, "hello", should.NotContainSubstring("lo"))
	ftb.MustFailWithLines("should.NotContainSubstring")
	ftb.Reset()

	Assert(ftb, 19, should.NotContainSubstring("lo"))
	ftb.MustBeWrongType("int", "string")
	ftb.Reset()
}

func TestHaveSuffix(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, "hello", should.HaveSuffix("lo"))
	ftb.MustPass()

	Assert(ftb, "hello", should.HaveSuffix("hel"))
	ftb.MustFailWithLines("should.HaveSuffix")
	ftb.Reset()

	Assert(ftb, 19, should.HaveSuffix("lo"))
	ftb.MustBeWrongType("int", "string")
	ftb.Reset()
}

func TestNotHaveSuffix(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, "hello", should.NotHaveSuffix("hel"))
	ftb.MustPass()

	Assert(ftb, "hello", should.NotHaveSuffix("lo"))
	ftb.MustFailWithLines("should.NotHaveSuffix")
	ftb.Reset()

	Assert(ftb, 19, should.NotHaveSuffix("lo"))
	ftb.MustBeWrongType("int", "string")
	ftb.Reset()
}

func TestHavePrefix(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, "hello", should.HavePrefix("hel"))
	ftb.MustPass()

	Assert(ftb, "nerp", should.HavePrefix("hel"))
	ftb.MustFailWithLines("should.HavePrefix")
	ftb.Reset()

	Assert(ftb, 19, should.HavePrefix("lo"))
	ftb.MustBeWrongType("int", "string")
	ftb.Reset()
}

func TestNotHavePrefix(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, "hello", should.NotHavePrefix("nerp"))
	ftb.MustPass()

	Assert(ftb, "hello", should.NotHavePrefix("hel"))
	ftb.MustFailWithLines("should.NotHavePrefix")
	ftb.Reset()

	Assert(ftb, 19, should.NotHavePrefix("lo"))
	ftb.MustBeWrongType("int", "string")
	ftb.Reset()
}
