// Copyright 2023 The LUCI Authors.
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

package exec

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"go.chromium.org/luci/common/errors"

	"go.chromium.org/luci/common/exec/internal/execmockctx"
)

var curExe, curExeErr = os.Executable()

type Cmd struct {
	// We embed the *Cmd so that users can drop in our struct where they
	// previously had an *"os/exec".Cmd with minimal code changes.
	*exec.Cmd

	// We store the original user-provided `name` for this Cmd in case we need to
	// fall back to passthrough mode.
	originalName string

	// ctx is only set if mocking is enabled for this process.
	ctx context.Context
}

func (c *Cmd) applyMock() (restore func(), err error) {
	if c.Err != nil {
		return nil, c.Err
	}
	if c.ctx == nil {
		return func() {}, nil
	}

	envVar, err := execmockctx.GetCreateMockImpl()(c.ctx, execmockctx.NewMockCriteria(c.Cmd), &c.Process)
	c.ctx = nil // we should never try to mock this Cmd again
	if err != nil {
		c.Err = err
		return nil, c.Err
	}
	if envVar == "" {
		// passthrough mode; we have to un-mock and possibly do a LookPath.
		c.Path = c.originalName
		if filepath.Base(c.Path) == c.Path {
			lp, err := LookPath(c.Path)
			if lp != "" {
				c.Path = lp
			}
			if err != nil {
				c.Err = err
			}
		}
		return func() {}, c.Err
	}

	oldPath := c.Path
	oldEnv := c.Env

	if curExeErr != nil {
		// should be impossible due to check in CommandContext... but double check
		// here just in case.
		panic(errors.Annotate(curExeErr, "impossible").Err())
	}
	c.Path = curExe
	if c.Env == nil {
		c.Env = append(os.Environ(), envVar)
	} else {
		c.Env = append(c.Env, envVar)
	}

	restore = func() {
		c.Path = oldPath
		c.Env = oldEnv
	}
	return
}

func (c *Cmd) CombinedOutput() ([]byte, error) {
	restore, err := c.applyMock()
	if err != nil {
		return nil, err
	}
	defer restore()

	return c.Cmd.CombinedOutput()
}

func (c *Cmd) Output() ([]byte, error) {
	restore, err := c.applyMock()
	if err != nil {
		return nil, err
	}
	defer restore()

	return c.Cmd.Output()
}

func (c *Cmd) Run() error {
	restore, err := c.applyMock()
	if err != nil {
		return err
	}
	defer restore()

	return c.Cmd.Run()
}

func (c *Cmd) Start() error {
	restore, err := c.applyMock()
	if err != nil {
		return err
	}
	defer restore()

	return c.Cmd.Start()
}

// We don't need to emulate these; the native cmd impl should take care of it.
// func (c *Cmd) StderrPipe() (io.ReadCloser, error)
// func (c *Cmd) StdinPipe() (io.WriteCloser, error)
// func (c *Cmd) StdoutPipe() (io.ReadCloser, error)
// func (c *Cmd) String() string
// func (c *Cmd) Wait() error

func commandImpl(ctx context.Context, name string, arg []string, mkFn func(ctx context.Context, name string, arg ...string) *exec.Cmd) *Cmd {
	ret := &Cmd{}
	if execmockctx.GetCreateMockImpl() == nil {
		ret.Cmd = mkFn(ctx, name, arg...)
		return ret
	}

	ret.originalName = name
	ret.ctx = ctx
	if curExeErr != nil {
		ret.Err = errors.Annotate(curExeErr, "cannot resolve os.Executable for execmock").Err()
		return ret
	}
	// We use curExe as the target executable because exec.CommandContext does
	// an implicit LookPath when `name` is non-absolute; If this is some binary
	// like "git" then CommandContext would do a LookPath "for real" even during
	// tests.
	//
	// We generate Path and Args as if they were resolved though, so that
	// programs can print them without unexpected output.
	ret.Cmd = mkFn(ctx, curExe)
	if filepath.Base(name) != name {
		// The user gave a name which would not be resolved via PATH; restore it.
		ret.Cmd.Path = name
	} else {
		// The user gave a `name` with the intent of resolving it from PATH.
		//
		// In this branch we "did the LookPath", and Path is expected to be (some)
		// absolute path; We know this context contains test mocks, so make
		// something up here which will be obvious if printed.
		if runtime.GOOS == "windows" {
			ret.Cmd.Path = filepath.Join(`C:\execmock\path`, name)
		} else {
			ret.Cmd.Path = filepath.Join(`/execmock/path`, name)
		}
	}
	ret.Cmd.Args = append([]string{name}, arg...)
	return ret

}

// CommandContext behaves like "os/exec".CommandContext, except that it can be
// mocked via the "go.chromium.org/luci/common/exec/execmock" package.
func CommandContext(ctx context.Context, name string, arg ...string) *Cmd {
	return commandImpl(ctx, name, arg, exec.CommandContext)
}

// Command behaves like "os/exec".Command, except that it can be
// mocked via the "go.chromium.org/luci/common/exec/execmock" package.
//
// Note that although this takes a Context, it does not bind the lifetime of
// the returned Cmd to `ctx`.
func Command(ctx context.Context, name string, arg ...string) *Cmd {
	return commandImpl(ctx, name, arg, func(_ context.Context, name string, arg ...string) *exec.Cmd {
		return exec.Command(name, arg...)
	})
}
