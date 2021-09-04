// Copyright 2021 The LUCI Authors.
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

package runtest

import (
	"fmt"
	"testing"

	"go.chromium.org/luci/cv/internal/run"

	. "github.com/smartystreets/goconvey/convey"
)

func TestShouldResembleRun(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		a, b  *run.Run
		diff  string
		diff2 string
	}{
		{
			name: "equal zero",
			a:    &run.Run{},
			b:    &run.Run{},
		},
		{
			name: "zero and nil",
			a:    &run.Run{},
			b:    nil,
			diff: "actual is not nil",
		},
		{
			name: "non-protos unequal",
			a:    &run.Run{ID: "alpha"},
			b:    &run.Run{ID: "bravo"},
			diff: `Expected: 'common.RunID("bravo")'`,
		},
		{
			name: "protos unequal",
			a:    &run.Run{ID: "alpha", Options: &run.Options{SkipTryjobs: true}},
			b:    &run.Run{ID: "alpha", Options: &run.Options{SkipTryjobs: false}},
			diff: `Actual:   'skip_tryjobs:`,
		},
		{
			name: "protos: nil vs non-nil",
			a:    &run.Run{ID: "alpha"},
			b:    &run.Run{ID: "alpha", Options: &run.Options{SkipTryjobs: false}},
			diff: `Actual:   '<nil>'`,
		},
		{
			name:  "protos and non-protos differ",
			a:     &run.Run{ID: "alpha", Options: &run.Options{SkipPresubmit: true}},
			b:     &run.Run{ID: "bravo", Options: &run.Options{SkipTryjobs: true}},
			diff:  `Actual:   'common.RunID("alpha")'`,
			diff2: `Actual:   'skip_presubmit:`,
		},
	}

	for i, c := range cases {
		i, c := i, c
		Convey(fmt.Sprintf("%2d: %s", i, c.name), t, func() {
			diff := ShouldResembleRun(c.a, c.b)
			if c.diff == "" {
				So(diff, ShouldEqual, "")
			} else {
				So(diff, ShouldContainSubstring, c.diff)
				So(diff, ShouldContainSubstring, c.diff2)
			}
		})
	}
}
