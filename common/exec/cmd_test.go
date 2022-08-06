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

package exec_test

import (
	"context"
	"errors"
	"os"
	"runtime"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/common/exec"
	"go.chromium.org/luci/common/exec/execmock"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestCmd(t *testing.T) {
	args := []string{"echo", "hello", "there"}
	if runtime.GOOS == "windows" {
		args = append([]string{"cmd.exe", "/c"}, args...)
	}
	var prog string
	prog, args = args[0], args[1:]

	t.Parallel()

	Convey(`Cmd`, t, func() {
		ctx := context.Background()

		Convey(`works without mocking`, func() {
			cmd := exec.CommandContext(ctx, prog, args...)
			data, err := cmd.Output()
			So(err, ShouldBeNil)
			So(data, ShouldResemble, []byte("hello there\n"))
		})

		Convey(`works with mocking`, func() {
			ctx, closer := execmock.Init(ctx)
			defer closer()

			(execmock.NewEntry(execmock.SimpleRunner{
				Stdout: "not what you expected\n",
			}).
				WithArgs("echo").
				WithLimit(1).
				Add(ctx))

			cmd := exec.CommandContext(ctx, prog, args...)
			data, err := cmd.CombinedOutput()
			So(err, ShouldBeNil)
			So(data, ShouldResemble, []byte("not what you expected\n"))

			Convey(`and still can't run it twice`, func() {
				So(cmd.Start(), ShouldErrLike, "exec: already started")
			})
		})

		Convey(`mocking without a fallback generates an error`, func() {
			ctx, closer := execmock.Init(ctx)
			defer closer()

			cmd := exec.CommandContext(ctx, prog, args...)
			So(cmd.Run(), ShouldErrLike, "execmock: no Entry for Cmd")
		})

		Convey(`can collect the remaining mocks`, func() {
			ctx, closer := execmock.Init(ctx)
			defer closer()

			(execmock.NewEntry(execmock.SimpleRunner{
				Stdout: "not what you expected\n",
			}).
				WithArgs("echo").
				WithLimit(1).
				Add(ctx))
			(execmock.NewEntry(execmock.SimpleRunner{
				Stdout: "a different outcome\n",
			}).
				WithArgs("echo").
				WithLimit(1).
				Add(ctx))
			(execmock.NewEntry(execmock.SimpleRunner{
				ExitCode: 100,
			}).
				Add(ctx))

			cmd := exec.CommandContext(ctx, prog, args...)
			data, err := cmd.Output()
			So(err, ShouldBeNil)
			So(data, ShouldResemble, []byte("not what you expected\n"))

			cmd = exec.CommandContext(ctx, prog, args...)
			data, err = cmd.Output()
			So(err, ShouldBeNil)
			So(data, ShouldResemble, []byte("a different outcome\n"))

			unused, misses := execmock.ResetState(ctx)
			So(unused, ShouldHaveLength, 1)
			So(unused[0].Runner, ShouldResemble, execmock.SimpleRunner{
				ExitCode: 100,
			})

			So(misses, ShouldBeEmpty)

			unused, misses = execmock.ResetState(ctx)
			So(unused, ShouldBeNil)
			So(misses, ShouldBeNil)
		})

		Convey(`can detect misses`, func() {
			ctx, closer := execmock.Init(ctx)
			defer closer()

			cmd := exec.CommandContext(ctx, prog, args...)
			So(cmd.Run(), ShouldErrLike, "no Entry for")

			unused, misses := execmock.ResetState(ctx)
			So(unused, ShouldBeNil)
			So(misses, ShouldHaveLength, 1)
			So(misses[0], ShouldResemble, execmock.MockCriteria{
				Args: append([]string{prog}, args...),
			})
		})

		Convey(`can simulate a startup error`, func() {
			ctx, closer := execmock.Init(ctx)
			defer closer()

			(execmock.NewErrEntry(errors.New("start boom")).
				WithArgs("echo").
				WithLimit(1).
				Add(ctx))

			cmd := exec.CommandContext(ctx, prog, args...)
			So(cmd.Run(), ShouldErrLike, "start boom")

			Convey(`which persists`, func() {
				So(cmd.Start(), ShouldErrLike, "start boom")
			})
		})

	})

}

func TestMain(m *testing.M) {
	execmock.Intercept()
	os.Exit(m.Run())
}
