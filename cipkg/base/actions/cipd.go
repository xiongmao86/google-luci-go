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
	"os"
	"path/filepath"
	"strings"

	"go.chromium.org/luci/cipkg/core"
	"go.chromium.org/luci/common/exec"
	"go.chromium.org/luci/common/system/environ"

	"github.com/spf13/afero"
)

// ActionCIPDExportTransformer is the default transformer for cipd action.
func ActionCIPDExportTransformer(a *core.ActionCIPDExport, deps []PackageDependency) (*core.Derivation, error) {
	return ReexecDerivation(a, deps, true)
}

// ActionCIPDExportExecutor is the default executor for cipd action.
func ActionCIPDExportExecutor(ctx context.Context, a *core.ActionCIPDExport, dstFS afero.Fs) error {
	env := environ.FromCtx(ctx)
	env.Update(environ.New(a.Env))
	cmd := CIPDCommand(ctx, "export", "--root", env.Get("out"), "--ensure-file", "-")
	cmd.Env = env.Sorted()
	cmd.Stdin = strings.NewReader(a.EnsureFile)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// CIPDCommand creates a exec.Cmd for cipd which lookup and expands 'cipd' to
// it's path. exec.Command already did that and store the path in Cmd.Path,
// but doesn't work properly for .bat script.
func CIPDCommand(ctx context.Context, arg ...string) *exec.Cmd {
	cipd := lookup("cipd")

	// Use cmd to execute batch file on windows.
	if filepath.Ext(cipd) == ".bat" {
		return exec.CommandContext(ctx, lookup("cmd.exe"), append([]string{"/C", cipd}, arg...)...)
	}

	return exec.CommandContext(ctx, cipd, arg...)
}

func lookup(bin string) string {
	if path, err := exec.LookPath(bin); err == nil {
		return path
	}
	return bin
}
