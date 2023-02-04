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
	fullArgs := args
	var prog string
	prog, args = args[0], args[1:]

	t.Parallel()

	Convey(`Cmd`, t, func() {
		ctx := execmock.Init(context.Background())

		Convey(`works with pasthrough`, func() {
			execmock.Passthrough.Mock(ctx)

			cmd := exec.CommandContext(ctx, prog, args...)
			data, err := cmd.Output()
			So(err, ShouldBeNil)
			So(data, ShouldResemble, []byte("hello there\n"))
		})

		Convey(`works with mocking`, func() {
			execmock.Simple.
				WithArgs("echo").
				WithLimit(1).
				Mock(ctx, execmock.SimpleOpts{
					Stdout: "not what you expected\n",
				})

			cmd := exec.CommandContext(ctx, prog, args...)
			data, err := cmd.CombinedOutput()
			So(err, ShouldBeNil)
			So(data, ShouldResemble, []byte("not what you expected\n"))

			Convey(`and still can't run it twice`, func() {
				So(cmd.Start(), ShouldErrLike, "exec: already started")
			})
		})

		Convey(`mocking without a fallback generates an error`, func() {
			cmd := exec.CommandContext(ctx, prog, args...)
			So(cmd.Run(), ShouldErrLike, "no mock matches")
		})

		Convey(`can collect the remaining mocks`, func() {
			echoSingle := execmock.Simple.WithArgs("echo").WithLimit(1)

			notExpected := echoSingle.Mock(ctx, execmock.SimpleOpts{
				Stdout: "not what you expected\n",
			})

			different := echoSingle.Mock(ctx, execmock.SimpleOpts{
				Stdout: "a different outcome\n",
			})

			exit100 := echoSingle.Mock(ctx, execmock.SimpleOpts{
				ExitCode: 100,
			})

			cmd := exec.CommandContext(ctx, prog, args...)
			data, err := cmd.Output()
			So(err, ShouldBeNil)
			So(data, ShouldResemble, []byte("not what you expected\n"))

			So(notExpected.Get(), ShouldHaveLength, 1)
			So(different.Get(), ShouldHaveLength, 0)
			So(exit100.Get(), ShouldHaveLength, 0)

			cmd = exec.CommandContext(ctx, prog, args...)
			data, err = cmd.Output()
			So(err, ShouldBeNil)
			So(data, ShouldResemble, []byte("a different outcome\n"))

			So(notExpected.Get(), ShouldHaveLength, 1)
			So(different.Get(), ShouldHaveLength, 1)
			So(exit100.Get(), ShouldHaveLength, 0)

			cmd = exec.CommandContext(ctx, prog, args...)
			_, err = cmd.Output()
			So(err, ShouldErrLike, "exit status 100")
			So(cmd.ProcessState.ExitCode(), ShouldEqual, 100)

			So(notExpected.Get(), ShouldHaveLength, 1)
			So(different.Get(), ShouldHaveLength, 1)
			So(exit100.Get(), ShouldHaveLength, 1)
		})

		Convey(`can detect misses`, func() {
			cmd := exec.CommandContext(ctx, prog, args...)
			So(cmd.Run(), ShouldErrLike, "no mock matches")

			misses := execmock.ResetState(ctx)
			So(misses, ShouldHaveLength, 1)
			So(misses[0].Args, ShouldResemble, fullArgs)
		})

		Convey(`can simulate a startup error`, func() {
			execmock.MockStartError.WithArgs("echo").WithLimit(1).Mock(ctx, errors.New("start boom"))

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
