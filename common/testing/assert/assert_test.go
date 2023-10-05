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

package assert

import (
	"fmt"
	"testing"

	"go.chromium.org/luci/common/testing/assert/assertimpl"
)

type fakeTB struct {
	lines  []string
	failed bool
}

var _ testingTB = &fakeTB{}

func (f *fakeTB) Log(args ...any) {
	f.lines = append(f.lines, fmt.Sprint(args...))
}

func (f *fakeTB) Helper()  {}
func (f *fakeTB) Fail()    { f.failed = true }
func (f *fakeTB) FailNow() { f.failed = true }

func TestAssertFail(t *testing.T) {
	ftb := fakeTB{}

	Assert(&ftb, 102, func(actual any) *assertimpl.Result {
		if actual != 100 {
			return assertimpl.NewResult("should.Be100")
		}
		return nil
	})

	if numLines := len(ftb.lines); numLines != 1 {
		t.Fatalf("lines has bad legnth: %d != 1", numLines)
	}
	if ftb.lines[0] != "should.Be100 FAILED" {
		t.Fatalf("bad line 0: %q", ftb.lines[0])
	}
	if !ftb.failed {
		t.Fatal("Assert didn't fail")
	}
}

func TestAssertPass(t *testing.T) {
	ftb := fakeTB{}

	Assert(&ftb, 100, func(actual any) *assertimpl.Result {
		if actual != 100 {
			return assertimpl.NewResult("should.Be100")
		}
		return nil
	})
	if ftb.failed {
		t.Fatal("Assert failed")
	}
}

func TestAssertBadType(t *testing.T) {
	ftb := fakeTB{}

	Assert(&ftb, 100, func(actual string) *assertimpl.Result {
		if actual != "hello" {
			return assertimpl.NewResult("should.BeHello")
		}
		return nil
	})

	if numLines := len(ftb.lines); numLines != 2 {
		t.Fatalf("lines has bad legnth: %d != 2", numLines)
	}
	if ftb.lines[0] != "builtin.LosslessConvertTo[string] FAILED" {
		t.Fatalf("bad line 0: %q", ftb.lines[0])
	}
	if ftb.lines[1] != "  Because: Unable to convert `int`." {
		t.Fatalf("bad line 1: %q", ftb.lines[1])
	}
	if !ftb.failed {
		t.Fatal("Assert didn't fail")
	}
}
