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

package ftt

import (
	"testing"

	. "go.chromium.org/luci/common/testing/assert"

	"go.chromium.org/luci/common/testing/assert/should"
)

func TestUnstableSuiteNamesInner(t *testing.T) {
	t.Parallel()
	externalState := ""
	getNextName := func() string {
		externalState += "a"
		return externalState
	}

	msgBuf := &messageBufferForTest{}

	topLevel("stable", t, func(t *Test) {
		t.Run("another", func(t *Test) {
			t.Run("unrelated", func(t *Test) {
			})
			t.Run(getNextName(), func(t *Test) {
				t.Fatal("we should never see this")
			})
			t.Run("extra", func(t *Test) {
			})
		})
	}, false, msgBuf)

	Assert(t, msgBuf.buf, should.HaveLength(1))
	Assert(t, msgBuf.buf[0].methodName, should.Equal("Errorf"))
	Assert(t, msgBuf.buf[0].message, should.ContainSubstring(`Failed to find "stable/another"/ftt.Run("aa")`))
	Assert(t, msgBuf.buf[0].message, should.ContainSubstring(`found [unrelated aaa extra]`))
}

func TestUnstableSuiteNamesTopLevel(t *testing.T) {
	t.Parallel()

	externalState := ""
	getNextName := func() string {
		externalState += "a"
		return externalState
	}

	msgBuf := &messageBufferForTest{}

	topLevel("stable", t, func(t *Test) {
		t.Run(getNextName(), func(t *Test) {
			t.Fatal("we should never see this")
		})
	}, false, msgBuf)

	Assert(t, msgBuf.buf, should.HaveLength(1))
	Assert(t, msgBuf.buf[0].methodName, should.Equal("Errorf"))
	Assert(t, msgBuf.buf[0].message, should.ContainSubstring(`Failed to find "stable"/ftt.Run("a")`))
	Assert(t, msgBuf.buf[0].message, should.ContainSubstring(`found [aa]`))
}

func TestDuplicateSuiteNames(t *testing.T) {
	t.Parallel()

	msgBuf := &messageBufferForTest{}

	topLevel("stable", t, func(t *Test) {
		t.Run("someTest", func(t *Test) {
		})
		t.Run("someTest", func(t *Test) {
		})
	}, false, msgBuf)

	Assert(t, msgBuf.buf, should.HaveLength(2))
	Assert(t, msgBuf.buf[0].methodName, should.Equal("Fatalf"))
	Assert(t, msgBuf.buf[0].message, should.ContainSubstring(`Found duplicate test suite`))
	Assert(t, msgBuf.buf[0].message, should.ContainSubstring(`someTest`))
	Assert(t, msgBuf.buf[1].methodName, should.Equal("FailNow"))
}

func testDoublePanic(t *testing.T) {
	t.Parallel()

	msgBuf := &messageBufferForTest{absorbAllPanics: true}

	topLevel("top", t, func(t *Test) {
		defer func() {
			panic("something else")
		}()
		Assert(t, false, should.BeTrue)
	}, false, msgBuf)

	Assert(t, msgBuf.buf, should.HaveLength(2))
	Assert(t, msgBuf.buf[0].methodName, should.Equal("Fatal"))
	// Assert(t, msgBuf.buf[0].message, should.ContainSubstring(should.BeTrue(false).Because))
	Assert(t, msgBuf.buf[1].methodName, should.Equal("PANIC"))

	Assert(t, msgBuf.absorbedPanics, should.Resemble([]any{"something else"}))
}

func testSo(t *testing.T) {
	t.Parallel()

	msgBuf := &messageBufferForTest{absorbAllPanics: true}

	topLevel("top", t, func(t *Test) {
		Assert(t, true, should.BeFalse)
	}, false, msgBuf)

	Assert(t, msgBuf.buf, should.HaveLength(2))
	Assert(t, msgBuf.buf[0].methodName, should.Equal("Fatal"))
	// Assert(t, msgBuf.buf[0].message, should.ContainSubstring(should.BeFalse(true).Because))
	Assert(t, msgBuf.buf[1].methodName, should.Equal("FailNow"))
}

func testCheck(t *testing.T) {
	t.Parallel()

	msgBuf := &messageBufferForTest{absorbAllPanics: true}

	topLevel("top", t, func(t *Test) {
		if Check(t, true, should.BeFalse) {
			t.Fatal("Check returned true?")
		}
	}, false, msgBuf)

	Assert(t, msgBuf.buf, should.HaveLength(1))
	Assert(t, msgBuf.buf[0].methodName, should.Equal("Error"))
	// Assert(t, msgBuf.buf[0].message, should.ContainSubstring(should.BeFalse(true).Because))
}
