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

package buildmerge

import (
	"fmt"
	"testing"

	"go.chromium.org/luci/logdog/common/types"

	. "github.com/smartystreets/goconvey/convey"

	. "go.chromium.org/luci/common/testing/assertions"
)

func TestAbsolutize(t *testing.T) {
	t.Parallel()
	Convey(`absolutize`, t, func() {
		calcFn := func(ns, streamName types.StreamName) (url string, viewUrl string) {
			return fmt.Sprintf("url://%s%s", ns, streamName), fmt.Sprintf("viewURL://%s%s", ns, streamName)
		}
		var ns types.StreamName = "ns/"
		Convey(`no-op if both urls are absolute`, func() {
			l := &logURLs{
				logURL:  "url://ns/log/foo",
				viewURL: "viewURL://ns/log/foo",
			}
			So(l.absolutize(ns, calcFn), ShouldBeNil)
			So(l.logURL, ShouldEqual, "url://ns/log/foo")
			So(l.viewURL, ShouldEqual, "viewURL://ns/log/foo")
		})

		Convey(`calc urls if log url is relative`, func() {
			l := &logURLs{
				logURL: "log/foo",
			}
			So(l.absolutize(ns, calcFn), ShouldBeNil)
			So(l.logURL, ShouldEqual, "url://ns/log/foo")
			So(l.viewURL, ShouldEqual, "viewURL://ns/log/foo")
			Convey(`overwrites provided view url`, func() {
				l := &logURLs{
					logURL:  "log/foo",
					viewURL: "Hi there!",
				}
				So(l.absolutize(ns, calcFn), ShouldBeNil)
				So(l.logURL, ShouldEqual, "url://ns/log/foo")
				So(l.viewURL, ShouldEqual, "viewURL://ns/log/foo")
			})
		})

		Convey(`error`, func() {
			Convey(`if log url is not a valid url`, func() {
				l := &logURLs{
					logURL: "😄://log/foo",
				}
				So(l.absolutize(ns, calcFn), ShouldErrLike, "bad log url")
			})

			Convey(`if log url is absolute`, func() {
				l := &logURLs{
					logURL: "url://ns/log/foo",
				}
				Convey(`but view url is invalid`, func() {
					l.viewURL = "😄://log/foo"
					So(l.absolutize(ns, calcFn), ShouldErrLike, "bad view url")
				})
				Convey(`but view url is not absolute`, func() {
					l.viewURL = "log/foo"
					So(l.absolutize(ns, calcFn), ShouldErrLike, "expected absolute view url, got")
				})
			})

			Convey(`if log url is relative but not a valid stream`, func() {
				l := &logURLs{
					logURL: "log/foo#key=value",
				}
				So(l.absolutize(ns, calcFn), ShouldErrLike, "bad log url", "illegal character")
			})

		})
	})
}
