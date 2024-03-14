// Copyright 2024 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package workflow

import (
	"context"
	"fmt"
	"os"
	"testing"

	"go.chromium.org/luci/common/exec/execmock"

	"go.chromium.org/luci/cipkg/core"

	. "github.com/smartystreets/goconvey/convey"
)

func TestExecutor(t *testing.T) {
	Convey("Test executor", t, func() {
		ctx := execmock.Init(context.Background())
		uses := execmock.Simple.Mock(ctx, execmock.SimpleInput{})
		out := t.TempDir()

		Convey("ok", func() {
			err := Execute(ctx, &ExecutionConfig{
				OutputDir:  out,
				WorkingDir: out,
				Stdin:      os.Stdin,
				Stdout:     os.Stdout,
				Stderr:     os.Stderr,
			}, &core.Derivation{
				Args: []string{"bin", "-args", "1"},
				Env:  []string{"env1=1", "env2=2"},
			})
			So(err, ShouldBeNil)
			usage := uses.Snapshot()
			So(usage[0].Args, ShouldEqual, []string{"bin", "-args", "1"})
			So(usage[0].Env.Sorted(), ShouldEqual, []string{"env1=1", "env2=2", fmt.Sprintf("out=%s", out)})
		})

		Convey("env - override out", func() {
			err := Execute(ctx, &ExecutionConfig{
				OutputDir:  out,
				WorkingDir: out,
				Stdin:      os.Stdin,
				Stdout:     os.Stdout,
				Stderr:     os.Stderr,
			}, &core.Derivation{
				Args: []string{"bin", "-args", "1"},
				Env:  []string{"env1=1", "env2=2", "out=something"},
			})
			So(err, ShouldBeNil)
			usage := uses.Snapshot()
			So(usage[0].Args, ShouldEqual, []string{"bin", "-args", "1"})
			So(usage[0].Env.Sorted(), ShouldEqual, []string{"env1=1", "env2=2", fmt.Sprintf("out=%s", out)})
		})
	})
}
