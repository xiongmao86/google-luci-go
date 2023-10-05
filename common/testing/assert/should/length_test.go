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

func TestHaveLength(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, "hello", should.HaveLength(5))
	ftb.MustPass()

	Assert(ftb, []int{1, 2, 3, 4, 5}, should.HaveLength(5))
	ftb.MustPass()

	Assert(ftb, map[int]struct{}{
		1: {},
		2: {},
		3: {},
		4: {},
		5: {},
	}, should.HaveLength(5))
	ftb.MustPass()

	Assert(ftb, [5]int{}, should.HaveLength(5))
	ftb.MustPass()

	Assert(ftb, &[5]int{}, should.HaveLength(5))
	ftb.MustPass()

	ch := make(chan int, 5)
	for i := 0; i < 5; i++ {
		ch <- i
	}
	Assert(ftb, ch, should.HaveLength(5))
	ftb.MustPass()

	Assert(ftb, "hello", should.HaveLength(7))
	ftb.MustFailWithLines("should.HaveLength", "Diff (len(actual) != expected): 5 != 7")
	ftb.Reset()

	Assert(ftb, struct{}{}, should.HaveLength(7))
	ftb.MustFailWithLines("should.HaveLength", "struct {} does not support `len()`")
	ftb.Reset()
}

func TestBeEmpty(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, "", should.BeEmpty)
	ftb.MustPass()

	Assert(ftb, []int{}, should.BeEmpty)
	ftb.MustPass()

	Assert(ftb, []int(nil), should.BeEmpty)
	ftb.MustPass()

	Assert(ftb, []int{1}, should.BeEmpty)
	ftb.MustFailWithLines("should.BeEmpty[[]int]")
	ftb.Reset()

	Assert(ftb, struct{}{}, should.BeEmpty)
	ftb.MustFailWithLines("should.BeEmpty", "struct {} does not support `len()`")
	ftb.Reset()
}

func TestNotBeEmpty(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, []int{1}, should.NotBeEmpty)
	ftb.MustPass()

	Assert(ftb, "", should.NotBeEmpty)
	ftb.MustFailWithLines("should.NotBeEmpty[string]")
	ftb.Reset()

	Assert(ftb, struct{}{}, should.NotBeEmpty)
	ftb.MustFailWithLines("should.NotBeEmpty", "struct {} does not support `len()`")
	ftb.Reset()
}
