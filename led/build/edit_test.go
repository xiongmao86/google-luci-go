// Copyright 2022 The LUCI Authors.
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

package build

import (
	"testing"

	bbpb "go.chromium.org/luci/buildbucket/proto"

	. "github.com/smartystreets/goconvey/convey"
)

func TestEdit(t *testing.T) {
	t.Parallel()

	Convey(`Edit`, t, func() {
		b := &bbpb.Build{}
		e := NewEditor(b)

		Convey(`ClearGerritChanges`, func() {
			b.Input.GerritChanges = []*bbpb.GerritChange{
				{
					Host:     "host",
					Project:  "project",
					Change:   1,
					Patchset: 1,
				},
			}
			e.ClearGerritChanges()
			So(e.Err(), ShouldBeNil)
			So(b.Input.GerritChanges, ShouldBeNil)
		})

		Convey(`AddGerritChange`, func() {
			b.Input.GerritChanges = []*bbpb.GerritChange{
				{
					Host:     "host",
					Project:  "project",
					Change:   1,
					Patchset: 1,
				},
			}

			Convey(`no duplicates`, func() {
				e.AddGerritChange(&bbpb.GerritChange{
					Host:     "host",
					Project:  "project",
					Change:   1,
					Patchset: 1,
				})
				So(e.Err(), ShouldBeNil)
				So(len(b.Input.GerritChanges), ShouldEqual, 1)
			})

			Convey(`works`, func() {
				e.AddGerritChange(&bbpb.GerritChange{
					Host:     "host",
					Project:  "project",
					Change:   1,
					Patchset: 3,
				})
				So(e.Err(), ShouldBeNil)
				So(len(b.Input.GerritChanges), ShouldEqual, 2)
			})
		})

		Convey(`RemoveGerritChange`, func() {
			b.Input.GerritChanges = []*bbpb.GerritChange{
				{
					Host:     "host",
					Project:  "project",
					Change:   1,
					Patchset: 1,
				},
			}

			Convey(`remove wrong cl`, func() {
				e.RemoveGerritChange(&bbpb.GerritChange{
					Host:     "host",
					Project:  "project",
					Change:   2,
					Patchset: 1,
				})
				So(e.Err(), ShouldBeNil)
				So(len(b.Input.GerritChanges), ShouldEqual, 1)
			})

			Convey(`works`, func() {
				e.RemoveGerritChange(&bbpb.GerritChange{
					Host:     "host",
					Project:  "project",
					Change:   1,
					Patchset: 1,
				})
				So(e.Err(), ShouldBeNil)
				So(len(b.Input.GerritChanges), ShouldEqual, 0)
			})
		})

		Convey(`CIPDPkgs`, func() {
			b.Input.GerritChanges = []*bbpb.GerritChange{
				{
					Host:     "host",
					Project:  "project",
					Change:   1,
					Patchset: 1,
				},
			}

			Convey(`remove wrong cl`, func() {
				e.RemoveGerritChange(&bbpb.GerritChange{
					Host:     "host",
					Project:  "project",
					Change:   2,
					Patchset: 1,
				})
				So(e.Err(), ShouldBeNil)
				So(len(b.Input.GerritChanges), ShouldEqual, 1)
			})

			Convey(`works`, func() {
				e.RemoveGerritChange(&bbpb.GerritChange{
					Host:     "host",
					Project:  "project",
					Change:   1,
					Patchset: 1,
				})
				So(e.Err(), ShouldBeNil)
				So(len(b.Input.GerritChanges), ShouldEqual, 0)
			})
		})
	})
}
