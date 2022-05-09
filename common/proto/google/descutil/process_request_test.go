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

package descutil

import (
	"sort"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
)

func TestCheckRequest(t *testing.T) {
	Convey("TestCheckRequest", t, func() {
		Convey(`does nothing when everything is skipped`, func() {
			r := &Msg{
				A: "deprecated",
				// B required
				C: "output only",
			}
			cleared, required, deprecated := ProcessRequest(r, IgnoreRequired, IgnoreDeprecated, SkipOutputOnly)

			So(cleared, ShouldBeEmpty)
			So(required, ShouldBeEmpty)
			So(deprecated, ShouldBeEmpty)

			So(r.A, ShouldEqual, "deprecated")
			So(r.B, ShouldEqual, "")
			So(r.C, ShouldEqual, "output only")
		})

		Convey(`reports deprecated fields`, func() {
			r := &Outer{
				A:   "deprecated",
				Msg: &Msg{A: "me too"},
			}

			Convey(`successfully`, func() {
				cleared, required, deprecated := ProcessRequest(r, IgnoreRequired)

				So(cleared, ShouldBeEmpty)
				So(required, ShouldBeEmpty)
				So(deprecated, ShouldResemble, []string{"a", "msg.a"})
			})

			Convey(`unless skipped`, func() {
				cleared, required, deprecated := ProcessRequest(r, IgnoreRequired, IgnoreDeprecated)

				So(cleared, ShouldBeEmpty)
				So(required, ShouldBeEmpty)
				So(deprecated, ShouldBeEmpty)
			})
		})

		Convey(`reports REQUIRED fields`, func() {
			r := &Outer{
				// B is required
				// msg.B is required, but `msg` is not, so we shouldn't see it.
			}
			cleared, required, deprecated := ProcessRequest(r)

			So(cleared, ShouldBeEmpty)
			So(required, ShouldResemble, []string{"b"})
			So(deprecated, ShouldBeEmpty)
		})

		Convey(`reports nested REQUIRED fields`, func() {
			r := &Outer{
				// B is required
				Msg: &Msg{}, // msg.B is required
			}
			cleared, required, deprecated := ProcessRequest(r)

			So(cleared, ShouldBeEmpty)
			So(required, ShouldResemble, []string{"b", "msg.b"})
			So(deprecated, ShouldBeEmpty)
		})

		Convey(`zeroes OUTPUT_ONLY`, func() {
			r := &Outer{
				C:             "zero me",
				Msg:           &Msg{Ok: "hi", C: "zero me, too"},
				OutputOnlyMsg: &Msg{Ok: "what's up"},
			}

			Convey(`successfully`, func() {
				cleared, required, deprecated := ProcessRequest(r, IgnoreRequired)

				So(cleared, ShouldResemble, []string{"c", "msg.c", "output_only_msg"})
				So(required, ShouldBeEmpty)
				So(deprecated, ShouldBeEmpty)

				So(r.C, ShouldBeEmpty)
				So(r.Msg.C, ShouldBeEmpty)
				So(r.OutputOnlyMsg, ShouldBeNil)
			})

			Convey(`unless skipped`, func() {
				cleared, required, deprecated := ProcessRequest(r, IgnoreRequired, SkipOutputOnly)

				So(cleared, ShouldBeEmpty)
				So(required, ShouldBeEmpty)
				So(deprecated, ShouldBeEmpty)

				So(r.C, ShouldEqual, "zero me")
				So(r.Msg.C, ShouldEqual, "zero me, too")
			})
		})

		Convey(`can see through lists`, func() {
			r := &Outer{
				Msgs: []*Msg{
					{Ok: "ok"},
					{A: "deprecated"},
					{B: "required"},
					{C: "output"},
				},
			}
			cleared, required, deprecated := ProcessRequest(r)

			So(cleared, ShouldResemble, []string{"msgs[3].c"})
			So(required, ShouldResemble, []string{"b", "msgs[0].b", "msgs[1].b", "msgs[3].b"})
			So(deprecated, ShouldResemble, []string{"msgs[1].a"})
		})

		Convey(`can see through int maps`, func() {
			r := &Outer{
				IntMap: map[int32]*Msg{
					0: {Ok: "ok"},
					1: {A: "deprecated"},
					2: {B: "required"},
					3: {C: "output"},
				},
			}
			cleared, required, deprecated := ProcessRequest(r)

			sort.Strings(required)

			So(cleared, ShouldResemble, []string{"int_map[3].c"})
			So(required, ShouldResemble, []string{"b", "int_map[0].b", "int_map[1].b", "int_map[3].b"})
			So(deprecated, ShouldResemble, []string{"int_map[1].a"})
		})

		Convey(`can see through str maps`, func() {
			r := &Outer{
				StrMap: map[string]*Msg{
					"zero":  {Ok: "ok"},
					"one":   {A: "deprecated"},
					"two":   {B: "required"},
					"three": {C: "output"},
				},
			}
			cleared, required, deprecated := ProcessRequest(r)

			sort.Strings(required)

			So(cleared, ShouldResemble, []string{`str_map["three"].c`})
			So(required, ShouldResemble, []string{`b`, `str_map["one"].b`, `str_map["three"].b`, `str_map["zero"].b`})
			So(deprecated, ShouldResemble, []string{`str_map["one"].a`})
		})

		Convey(`can set a base prefix`, func() {
			r := &Outer{
				StrMap: map[string]*Msg{
					"zero":  {Ok: "ok"},
					"one":   {A: "deprecated"},
					"two":   {B: "required"},
					"three": {C: "output"},
				},
			}
			cleared, required, deprecated := ProcessRequest(r, BasePrefix("hey|"))

			sort.Strings(required)

			So(cleared, ShouldResemble, []string{`hey|str_map["three"].c`})
			So(required, ShouldResemble, []string{`hey|b`, `hey|str_map["one"].b`, `hey|str_map["three"].b`, `hey|str_map["zero"].b`})
			So(deprecated, ShouldResemble, []string{`hey|str_map["one"].a`})
		})
	})
}
