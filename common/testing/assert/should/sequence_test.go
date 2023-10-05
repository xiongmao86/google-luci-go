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

func TestBeIn(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 10, should.BeIn(7, 8, 9, 10, 11))
	ftb.MustPass()

	Assert(ftb, "hi", should.BeIn("hi", "there"))
	ftb.MustPass()

	Assert(ftb, 10, should.BeIn("hi", "there"))
	ftb.MustBeWrongType("int", "string")
	ftb.Reset()

	Assert(ftb, 9, should.BeIn(1, 2, 3))
	ftb.MustFailWithLines("should.BeIn", "Item: 9", "Collection: []int{1, 2, 3}")
	ftb.Reset()
}

func TestNotBeIn(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 9, should.NotBeIn(1, 2, 3))
	ftb.MustPass()

	Assert(ftb, 10, should.NotBeIn(7, 8, 9, 10, 11))
	ftb.MustFailWithLines("should.NotBeIn", "Item: 10", "Collection:")
	ftb.Reset()

	Assert(ftb, "hi", should.NotBeIn("hi", "there"))
	ftb.MustFailWithLines("should.NotBeIn")
	ftb.Reset()

	Assert(ftb, 10, should.BeIn("hi", "there"))
	ftb.MustBeWrongType("int", "string")
	ftb.Reset()
}

func TestContain(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, []int{7, 8, 9, 10, 11}, should.Contain(10))
	ftb.MustPass()

	Assert(ftb, []string{"hi", "there"}, should.Contain("hi"))
	ftb.MustPass()

	Assert(ftb, []string{"hi", "there"}, should.Contain(10))
	ftb.MustBeWrongType("[]string", "[]int")
	ftb.Reset()

	Assert(ftb, []int{1, 2, 3}, should.Contain(9))
	ftb.MustFailWithLines("should.Contain", "Item: 9", "Collection: []int{1, 2, 3}")
	ftb.Reset()
}

func TestNotContain(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, []int{1, 2, 3}, should.NotContain(9))
	ftb.MustPass()

	Assert(ftb, []int{7, 8, 9, 10, 11}, should.NotContain(10))
	ftb.MustFailWithLines("should.NotContain", "Item: 10", "Collection:")
	ftb.Reset()

	Assert(ftb, []string{"hi", "there"}, should.NotContain("hi"))
	ftb.MustFailWithLines("should.NotContain")
	ftb.Reset()

	Assert(ftb, []string{"hi", "there"}, should.NotContain(10))
	ftb.MustBeWrongType("[]string", "[]int")
	ftb.Reset()
}
