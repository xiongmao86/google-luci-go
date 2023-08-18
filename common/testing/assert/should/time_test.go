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
	"strings"
	"testing"
	"time"

	"go.chromium.org/luci/common/clock/testclock"
	. "go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/assertimpl"
	"go.chromium.org/luci/common/testing/assert/should"
)

func TestHappenBefore(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	now := testclock.TestRecentTimeLocal

	Assert(ftb, now.Add(-time.Second), should.HappenBefore(now))
	ftb.MustPass()

	Assert(ftb, now, should.HappenBefore(now))
	ftb.MustFailWithLines("should.HappenBefore", "Because", "Times were equal")
	ftb.Reset()

	Assert(ftb, now.Add(time.Second), should.HappenBefore(now))
	ftb.MustFailWithLines("should.HappenBefore", "Diff", "time.Time")
	ftb.Reset()

	Assert(ftb, 100, should.HappenBefore(now))
	ftb.MustBeWrongType("int", "time.Time")
}

func TestHappenOnOrBefore(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	now := testclock.TestRecentTimeLocal

	Assert(ftb, now.Add(-time.Second), should.HappenOnOrBefore(now))
	ftb.MustPass()

	Assert(ftb, now, should.HappenOnOrBefore(now))
	ftb.MustPass()

	Assert(ftb, now.Add(time.Second), should.HappenOnOrBefore(now))
	ftb.MustFailWithLines("should.HappenOnOrBefore", "Diff", "time.Time")
	ftb.Reset()

	Assert(ftb, 100, should.HappenOnOrBefore(now))
	ftb.MustBeWrongType("int", "time.Time")
}

func TestHappenAfter(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	now := testclock.TestRecentTimeLocal

	Assert(ftb, now.Add(time.Second), should.HappenAfter(now))
	ftb.MustPass()

	Assert(ftb, now, should.HappenAfter(now))
	ftb.MustFailWithLines("should.HappenAfter", "Because", "Times were equal")
	ftb.Reset()

	Assert(ftb, now.Add(-time.Second), should.HappenAfter(now))
	ftb.MustFailWithLines("should.HappenAfter", "Diff", "time.Time")
	ftb.Reset()

	Assert(ftb, 100, should.HappenAfter(now))
	ftb.MustBeWrongType("int", "time.Time")
}

func TestHappenOnOrAfter(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	now := testclock.TestRecentTimeLocal

	Assert(ftb, now.Add(time.Second), should.HappenOnOrAfter(now))
	ftb.MustPass()

	Assert(ftb, now, should.HappenOnOrAfter(now))
	ftb.MustPass()

	Assert(ftb, now.Add(-time.Second), should.HappenOnOrAfter(now))
	ftb.MustFailWithLines("should.HappenOnOrAfter", "Diff", "time.Time")
	ftb.Reset()

	Assert(ftb, 100, should.HappenOnOrAfter(now))
	ftb.MustBeWrongType("int", "time.Time")
}

func TestHappenOnOrBetween(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	now := testclock.TestRecentTimeLocal

	caught := func() (caught any) {
		defer func() { caught = recover() }()
		should.HappenOnOrBetween(now.Add(time.Second), now)
		return nil
	}()
	if caught == nil {
		t.Fatal("lower > now didn't panic")
	}
	if errS, sub := caught.(error).Error(), "should.HappenOnOrBetween"; !strings.Contains(errS, sub) {
		t.Fatalf("caught error did not contain %q: %q", sub, errS)
	}

	Assert(ftb, now, should.HappenOnOrBetween(now.Add(-time.Second), now.Add(time.Second)))
	ftb.MustPass()

	Assert(ftb, now, should.HappenOnOrBetween(now, now))
	ftb.MustPass()

	later := now.Add(time.Second)
	Assert(ftb, now.Add(-time.Second), should.HappenOnOrBetween(now, later))
	ftb.MustFailWithLines("should.HappenOnOrBetween", fmt.Sprintf("Expected: [%s, %s]", now, later))
	ftb.Reset()

	Assert(ftb, 100, should.HappenOnOrBetween(now, now))
	ftb.MustBeWrongType("int", "time.Time")
}

func TestHappenWithin(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	now := testclock.TestRecentTimeLocal

	caught := func() (caught any) {
		defer func() { caught = recover() }()
		should.HappenWithin(now, -time.Second)
		return nil
	}()
	if caught == nil {
		t.Fatal("delta < 0 didn't panic")
	}
	if errS, sub := caught.(error).Error(), "should.HappenWithin"; !strings.Contains(errS, sub) {
		t.Fatalf("caught error did not contain %q: %q", sub, errS)
	}

	Assert(ftb, now, should.HappenWithin(now.Add(-time.Second), time.Second))
	ftb.MustPass()
	Assert(ftb, now, should.HappenWithin(now, time.Second))
	ftb.MustPass()
	Assert(ftb, now.Add(time.Second), should.HappenWithin(now, time.Second))
	ftb.MustPass()

	Assert(ftb, now, should.HappenWithin(now, 0))
	ftb.MustPass()

	Assert(ftb, now.Add(-2*time.Second), should.HappenWithin(now, time.Second))
	ftb.MustFailWithLines("should.HappenWithin", fmt.Sprintf("Expected: %v ± %v", now, time.Second))
	ftb.Reset()

	Assert(ftb, 100, should.HappenWithin(now, time.Second))
	ftb.MustBeWrongType("int", "time.Time")
}
