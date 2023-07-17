// Copyright 2023 The LUCI Authors.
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

package actions

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"go.chromium.org/luci/cipkg/core"
	"go.chromium.org/luci/cipkg/internal/testutils"
	"go.chromium.org/luci/common/system/environ"

	. "github.com/smartystreets/goconvey/convey"
	"github.com/spf13/afero"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

func TestProcessReexec(t *testing.T) {
	Convey("Test action processor for reexec", t, func() {
		ap := NewActionProcessor("", testutils.NewMockPackageManage(""))

		reexec := &core.ActionReexec{}

		pkg, err := ap.Process(&core.Action{
			Name: "url",
			Spec: &core.Action_Reexec{Reexec: reexec},
		})
		So(err, ShouldBeNil)

		checkReexecArg(pkg.Derivation.Args, reexec)
	})
}

func TestReexecExecuteReexec(t *testing.T) {
	Convey("Test re-execute action reexec", t, func() {
		ctx := context.Background()
		ap := NewActionProcessor("", testutils.NewMockPackageManage(""))

		pkg, err := ap.Process(ReexecDependency().Action)
		So(err, ShouldBeNil)

		dst := testutils.NewAferoMemMapFs()
		runWithDrv(ctx, dst, pkg.Derivation)

		{
			self, err := os.Executable()
			So(err, ShouldBeNil)

			srcFile, err := os.Open(self)
			So(err, ShouldBeNil)
			srcBytes, err := io.ReadAll(srcFile)
			So(err, ShouldBeNil)

			cipkgExec := filepath.FromSlash("out/cipkg_exec")
			if runtime.GOOS == "windows" {
				cipkgExec = filepath.FromSlash("out/cipkg_exec.exe")
			}
			dstFile, err := dst.Open(cipkgExec)
			So(err, ShouldBeNil)
			dstBytes, err := io.ReadAll(dstFile)
			So(err, ShouldBeNil)

			So(dstBytes, ShouldResemble, srcBytes)
		}
	})
}

func runWithDrv(ctx context.Context, dst afero.Fs, drv *core.Derivation) {
	env := environ.New(drv.Env)
	env.Set("out", "out")
	NewMain().RunWithArgs(ctx, dst, env, drv.Args, func() {
		panic("unreachable")
	})
}

func checkReexecArg(args []string, m proto.Message) {
	m, err := anypb.New(m)
	So(err, ShouldBeNil)
	b, err := protojson.Marshal(m)
	So(err, ShouldBeNil)
	So(args, ShouldContain, string(b))
}
