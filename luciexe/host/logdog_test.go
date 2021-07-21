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

package host

import (
	"fmt"
	"path/filepath"
	"testing"

	"go.chromium.org/luci/common/system/environ"
	"go.chromium.org/luci/logdog/client/butlerlib/bootstrap"

	. "github.com/smartystreets/goconvey/convey"
)

func TestLogdog(t *testing.T) {
	Convey(`FileBasedLogdog`, t, func() {
		env := environ.New([]string{
			fmt.Sprintf("%s=file:///tmp", bootstrap.EnvCoordinatorHost),
		})
		l := newLogdogFromEnv(env)
		Convey(`CalcURLs`, func() {
			url, viewURL := l.CalcURLs("ns/", "log/foo")
			So(url, ShouldEqual, "file:///tmp/ns/log/foo")
			So(viewURL, ShouldEqual, filepath.FromSlash("file:///tmp/ns/log/foo"))
		})
		Convey(`IsAbsoluteURLs`, func() {
			So(l.IsAbsoluteURL("log/foo"), ShouldBeFalse)
			So(l.IsAbsoluteURL("logdog://a/b/c/+/log/foo"), ShouldBeFalse)
			So(l.IsAbsoluteURL("file:///tmp/ns/log/foo"), ShouldBeTrue)
			So(l.IsAbsoluteURL("file:///temp/another_ns/log/bar"), ShouldBeTrue)
		})
	})

	Convey(`RemoteLogdog`, t, func() {
		env := environ.New([]string{
			fmt.Sprintf("%s=logdog.example.com", bootstrap.EnvCoordinatorHost),
			fmt.Sprintf("%s=infra", bootstrap.EnvStreamProject),
			fmt.Sprintf("%s=prefix/a", bootstrap.EnvStreamPrefix),
		})
		l := newLogdogFromEnv(env)
		Convey(`CalcURLs`, func() {
			url, viewURL := l.CalcURLs("ns/", "log/foo")
			So(url, ShouldEqual, "logdog://logdog.example.com/infra/prefix/a/+/ns/log/foo")
			So(viewURL, ShouldEqual, filepath.FromSlash("https://logdog.example.com/logs/infra/prefix/a/+/ns/log/foo"))
		})
		Convey(`IsAbsoluteURLs`, func() {
			So(l.IsAbsoluteURL("log/foo"), ShouldBeFalse)
			So(l.IsAbsoluteURL("logdog://logdog.example.com/infra/prefix/a/+/ns/log/foo"), ShouldBeTrue)
			So(l.IsAbsoluteURL("logdog://a.example.com/b/c/+/ns/log/bar"), ShouldBeTrue)
			So(l.IsAbsoluteURL("file:///tmp/ns/log/foo"), ShouldBeFalse)
		})
	})
}
