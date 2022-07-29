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

package pattern_test

import (
	"regexp"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/common/data/pattern"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestAutoPattern(t *testing.T) {
	t.Parallel()

	Convey(`Make`, t, func() {
		Convey(`works`, func() {
			Convey(`with empty input`, func() {
				pat, err := pattern.Make()
				So(err, ShouldBeNil)
				So(pat, ShouldBeNil)
			})

			Convey(`with a literal`, func() {
				pat, err := pattern.Make("hello")
				So(err, ShouldBeNil)
				So(pat, ShouldResemble, pattern.Pattern{pattern.LiteralMatcher("hello")})
			})

			Convey(`with string regexp`, func() {
				pat, err := pattern.Make("/hello/")
				So(err, ShouldBeNil)
				So(pat, ShouldHaveLength, 1)
				So(pat[0], ShouldHaveSameTypeAs, pattern.RegexpMatcher{})
				rem := pat[0].(pattern.RegexpMatcher)
				So(rem.R.String(), ShouldEqual, "hello")
			})

			Convey(`with raw regexp`, func() {
				pat, err := pattern.Make(regexp.MustCompile("hello"))
				So(err, ShouldBeNil)
				So(pat, ShouldHaveLength, 1)
				So(pat[0], ShouldHaveSameTypeAs, pattern.RegexpMatcher{})
				rem := pat[0].(pattern.RegexpMatcher)
				So(rem.R.String(), ShouldEqual, "hello")
			})

			Convey(`with string ellipsis`, func() {
				pat, err := pattern.Make("...")
				So(err, ShouldBeNil)
				So(pat, ShouldResemble, pattern.Pattern{pattern.Ellipsis})
			})

			Convey(`with string edges`, func() {
				pat, err := pattern.Make("^", "$")
				So(err, ShouldBeNil)
				So(pat, ShouldResemble, pattern.Pattern{pattern.Edge, pattern.Edge})
			})

			Convey(`with a LiteralMatcher`, func() {
				pat, err := pattern.Make(pattern.LiteralMatcher("..."))
				So(err, ShouldBeNil)
				So(pat, ShouldResemble, pattern.Pattern{pattern.LiteralMatcher("...")})
			})

			Convey(`with Ellipsis`, func() {
				pat, err := pattern.Make(pattern.Ellipsis)
				So(err, ShouldBeNil)
				So(pat, ShouldResemble, pattern.Pattern{pattern.Ellipsis})
			})

			Convey(`with Edge`, func() {
				pat, err := pattern.Make(pattern.Edge)
				So(err, ShouldBeNil)
				So(pat, ShouldResemble, pattern.Pattern{pattern.Edge})
			})

		})

		Convey(`fails`, func() {
			Convey(`with a bad regexp`, func() {
				_, err := pattern.Make("/unclosed(/")
				So(err, ShouldErrLike, "invalid regexp (i=0)")
			})

			Convey(`for random garbage`, func() {
				_, err := pattern.Make(199)
				So(err, ShouldErrLike, "invalid pattern type (i=0): int")
			})

			Convey(`with out of place edges`, func() {
				_, err := pattern.Make("$", "something")
				So(err, ShouldErrLike, "cannot use `$` for Edge except at end")

				_, err = pattern.Make("something", "^")
				So(err, ShouldErrLike, "cannot use `^` for Edge except at beginning")
			})

			Convey(`with many ellipsis`, func() {
				_, err := pattern.Make(pattern.Ellipsis, "...")
				So(err, ShouldErrLike, "cannot have multiple Ellipsis in a row (i=1)")
			})

			Convey(`with misplaced Edges`, func() {
				_, err := pattern.Make(pattern.Edge, "...", "stuff", pattern.Edge, "bonus")
				So(err, ShouldErrLike, "cannot have Edge in the middle of a Pattern (i=3)")
			})
		})
	})
}

func TestPatternMustMatch(t *testing.T) {
	t.Parallel()

	m := func(tokens ...interface{}) pattern.Pattern {
		ret, err := pattern.Make(tokens...)
		if err != nil {
			panic(err)
		}
		return ret
	}

	Convey(`Pattern.MustMatch`, t, func() {
		Convey(`works`, func() {
			Convey(`no match`, func() {
				So(m("narp").MustMatch("foo", "bar", "baz"), ShouldBeFalse)
			})

			Convey(`finds single strings`, func() {
				So(m("foo").MustMatch("foo", "bar", "baz"), ShouldBeTrue)
				So(m("bar").MustMatch("foo", "bar", "baz"), ShouldBeTrue)
				So(m("baz").MustMatch("foo", "bar", "baz"), ShouldBeTrue)

				So(m("narp").MustMatch("foo", "bar", "baz"), ShouldBeFalse)
			})

			Convey(`finds single regex`, func() {
				So(m("/ba./").MustMatch("foo", "bar", "baz"), ShouldBeTrue)
				So(m("/a/").MustMatch("foo", "bar", "baz"), ShouldBeTrue)
				So(m("/z$/").MustMatch("foo", "bar", "baz"), ShouldBeTrue)
				So(m("/^bar$/").MustMatch("foo", "bar", "baz"), ShouldBeTrue)

				So(m("/^a$/").MustMatch("foo", "bar", "baz"), ShouldBeFalse)
			})

			Convey(`finds string sequence`, func() {
				So(m().MustMatch("foo", "bar", "baz"), ShouldBeTrue)
				So(m("foo", "bar").MustMatch("foo", "bar", "baz"), ShouldBeTrue)
				So(m("bar", "baz").MustMatch("foo", "bar", "baz"), ShouldBeTrue)
				So(m("foo", "bar", "baz").MustMatch("foo", "bar", "baz"), ShouldBeTrue)

				So(m("foo", "baz").MustMatch("foo", "bar", "baz"), ShouldBeFalse)
			})

			Convey(`finds mixed sequence`, func() {
				So(m("/.o./", "bar", "/z/").MustMatch("foo", "bar", "baz"), ShouldBeTrue)

				So(m("/f/", "/z/", "/r/").MustMatch("foo", "bar", "baz"), ShouldBeFalse)
			})

			Convey(`finds ellipsis sequence`, func() {
				So(m("a", "foo", "...", "bar").MustMatch(
					"a", "foo", "narp", "bar"), ShouldBeTrue)

				So(m("foo", "...", "bar", "a").MustMatch(
					"foo", "bar", "a"), ShouldBeTrue)

				So(m("foo", "...", "bar", "...", "/^a/").MustMatch(
					"foo", "narp", "bar", "tarp", "stuff", "aardvark"), ShouldBeTrue)

				So(m("foo", "...", "bar").MustMatch(
					"foo", "narp"), ShouldBeFalse)
			})

			Convey(`respects Edges`, func() {
				So(m("^", "foo", "...", "bar").MustMatch(
					"foo", "narp", "bar"), ShouldBeTrue)

				So(m("foo", "...", "bar", "$").MustMatch(
					"a", "foo", "narp", "bar"), ShouldBeTrue)

				So(m("^", "foo", "...", "bar").MustMatch(
					"a", "foo", "narp", "bar"), ShouldBeFalse)

				So(m("foo", "...", "bar", "$").MustMatch(
					"a", "foo", "narp", "bar", "stuff"), ShouldBeFalse)
			})
		})

		Convey(`fails`, func() {
			Convey(`bad Ellipsis`, func() {
				So(func() {
					pattern.Pattern{pattern.Ellipsis, pattern.Ellipsis}.MustMatch("something")
				}, ShouldPanicLike, "cannot have multiple Ellipsis in a row")
			})

			Convey(`bad Edge`, func() {
				So(func() {
					pattern.Pattern{
						pattern.Edge,
						pattern.LiteralMatcher("stuff"),
						pattern.Edge,
						pattern.LiteralMatcher("more stuff"),
					}.MustMatch("something")
				}, ShouldPanicLike, "cannot have Edge in the middle of a Pattern")
			})
		})
	})

}
