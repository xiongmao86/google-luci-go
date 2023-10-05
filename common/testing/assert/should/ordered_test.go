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

func TestBeBetween(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 10, should.BeBetween(1, 100))
	ftb.MustPass()

	Assert(ftb, "hello", should.BeBetween("aaaa", "zzzzz"))
	ftb.MustPass()

	Assert(ftb, "hello", should.BeBetween("hello", "zzzzz"))
	ftb.MustFailWithLines("should.BeBetween", "Actual value was too low")
	ftb.Reset()

	Assert(ftb, "hello", should.BeBetween("aaaa", "hello"))
	ftb.MustFailWithLines("should.BeBetween", "Actual value was too high")
	ftb.Reset()

	mustErrPanicLike(t, "100 >= 10", func() {
		should.BeBetween(100, 10)
	})

	mustErrPanicLike(t, "10 >= 10", func() {
		should.BeBetween(10, 10)
	})

	Assert(ftb, struct{}{}, should.BeBetween("aaaa", "hello"))
	ftb.MustBeWrongType("struct {}", "string")
	ftb.Reset()
}

func TestBeBetweenOrEqual(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 10, should.BeBetweenOrEqual(1, 100))
	ftb.MustPass()

	Assert(ftb, "hello", should.BeBetweenOrEqual("aaaa", "zzzzz"))
	ftb.MustPass()

	Assert(ftb, "hello", should.BeBetweenOrEqual("hello", "zzzzz"))
	ftb.MustPass()

	Assert(ftb, "hello", should.BeBetweenOrEqual("aaaa", "hello"))
	ftb.MustPass()

	Assert(ftb, 10, should.BeBetweenOrEqual(10, 10))
	ftb.MustPass()

	Assert(ftb, "aaaa", should.BeBetweenOrEqual("hello", "zzzzz"))
	ftb.MustFailWithLines("should.BeBetweenOrEqual", "Actual value was too low")
	ftb.Reset()

	Assert(ftb, "zzzzz", should.BeBetweenOrEqual("aaaa", "hello"))
	ftb.MustFailWithLines("should.BeBetweenOrEqual", "Actual value was too high")
	ftb.Reset()

	mustErrPanicLike(t, "100 > 10", func() {
		should.BeBetweenOrEqual(100, 10)
	})

	Assert(ftb, struct{}{}, should.BeBetweenOrEqual("aaaa", "hello"))
	ftb.MustBeWrongType("struct {}", "string")
	ftb.Reset()
}

func TestBeLessThan(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 10, should.BeLessThan(100))
	ftb.MustPass()

	Assert(ftb, "aa", should.BeLessThan("hi"))
	ftb.MustPass()

	Assert(ftb, "hi", should.BeLessThan("hi"))
	ftb.MustFailWithLines("should.BeLessThan", "Actual value was too high")
	ftb.Reset()

	Assert(ftb, "zz", should.BeLessThan("hi"))
	ftb.MustFailWithLines("should.BeLessThan", "Actual value was too high")
	ftb.Reset()
}

func TestBeLessThanOrEqual(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 10, should.BeLessThanOrEqual(100))
	ftb.MustPass()

	Assert(ftb, "aa", should.BeLessThanOrEqual("hi"))
	ftb.MustPass()

	Assert(ftb, "hi", should.BeLessThanOrEqual("hi"))
	ftb.MustPass()

	Assert(ftb, "zz", should.BeLessThanOrEqual("hi"))
	ftb.MustFailWithLines("should.BeLessThanOrEqual", "Actual value was too high")
	ftb.Reset()
}

func TestBeGreaterThan(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 100, should.BeGreaterThan(10))
	ftb.MustPass()

	Assert(ftb, "hi", should.BeGreaterThan("aaaa"))
	ftb.MustPass()

	Assert(ftb, "hi", should.BeGreaterThan("hi"))
	ftb.MustFailWithLines("should.BeGreaterThan", "Actual value was too low")
	ftb.Reset()

	Assert(ftb, "hi", should.BeGreaterThan("zz"))
	ftb.MustFailWithLines("should.BeGreaterThan", "Actual value was too low")
	ftb.Reset()
}

func TestBeGreaterThanOrEqual(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, 100, should.BeGreaterThanOrEqual(10))
	ftb.MustPass()

	Assert(ftb, "hi", should.BeGreaterThanOrEqual("aaaa"))
	ftb.MustPass()

	Assert(ftb, "hi", should.BeGreaterThanOrEqual("hi"))
	ftb.MustPass()

	Assert(ftb, "hi", should.BeGreaterThanOrEqual("zz"))
	ftb.MustFailWithLines("should.BeGreaterThanOrEqual", "Actual value was too low")
	ftb.Reset()
}

func TestBeSorted(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, []string{"a", "b"}, should.BeSorted[string])
	ftb.MustPass()

	Assert(ftb, []string{"z", "a", "b"}, should.BeSorted[string])
	ftb.MustFailWithLines(
		"should.BeSorted",
		"Diff",
		"- \t\"z\"",
		"+ \t\"z\"",
	)
}
