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
	"fmt"
	"testing"

	. "go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/assertimpl"
	"go.chromium.org/luci/common/testing/assert/should"
)

func TestPanic(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, func() {
		panic("whee")
	}, should.Panic)
	ftb.MustPass()

	Assert(ftb, func() {
		// nope
	}, should.Panic)
	ftb.MustFailWithLines("should.Panic")
	ftb.Reset()

	Assert(ftb, 100, should.Panic)
	ftb.MustBeWrongType("int", "func()")
	ftb.Reset()
}

func TestPanicLike(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	err := fmt.Errorf("whee this is fun")

	Assert(ftb, func() {
		panic(err)
	}, should.PanicLike("whee"))
	ftb.MustPass()

	Assert(ftb, func() {
		panic("whee this is fun")
	}, should.PanicLike("whee"))
	ftb.MustPass()

	Assert(ftb, func() {
		panic(fmt.Errorf("stuff: %w", err))
	}, should.PanicLike(err))
	ftb.MustPass()

	Assert(ftb, func() {
		// nope
	}, should.PanicLike(err))
	ftb.MustFailWithLines("should.PanicLike[error]", "function did not panic")
	ftb.Reset()

	Assert(ftb, func() {
		panic(err)
	}, should.PanicLike(fmt.Errorf("whee")))
	ftb.MustFailWithLines("should.PanicLike[error]", "Actual does not contain the expected error")
	ftb.Reset()

	Assert(ftb, func() {
		panic("else")
	}, should.PanicLike("whee"))
	ftb.MustFailWithLines("should.PanicLike[string]", "missing substring")
	ftb.Reset()

	Assert(ftb, func() {
		panic("whee")
	}, should.PanicLike(err))
	ftb.MustFailWithLines("should.PanicLike[error]", "panic value was a string")
	ftb.Reset()

	Assert(ftb, func() {
		panic(100)
	}, should.PanicLike(err))
	ftb.MustFailWithLines("should.PanicLike[error]", "Recovered data was not")
	ftb.Reset()

	Assert(ftb, 100, should.PanicLike("hi"))
	ftb.MustBeWrongType("int", "func()")
	ftb.Reset()

	mustErrPanicLike(t, "expects a string or an error", func() {
		should.PanicLike(100)
	})
}
