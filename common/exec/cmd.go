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

package exec

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/exec/execmock"
)

var curExe, curExeErr = os.Executable()

type Cmd struct {
	// We embed the *Cmd so that users can drop in our struct where they
	// previously had an *"os/exec".Cmd with minimal code changes.
	*exec.Cmd

	// Various non-erroring functions can accumulate an error; we stash it here so
	// that functions which return an error can emit it.
	err error

	// If this Cmd was created under mock mode, this is non-nil.
	ms *execmock.MockState

	// Populated by applyMock on the first call if `err` is nil and `ms` is not
	// nil.
	e *execmock.Entry
}

func (c *Cmd) applyMock() (func(), error) {
	if c.err != nil {
		return nil, c.err
	}
	if c.ms == nil {
		return func() {}, nil
	}

	if c.e == nil {
		c.e = c.ms.GetEntry(execmock.MockCriteria{Args: c.Args, Env: c.Env})
		if c.e == nil {
			c.err = errors.Reason("execmock: no Entry for Cmd{args=%v, env=%v}", c.Args, c.Env).Err()
			return nil, c.err
		}
	}

	if c.e.StartError != nil {
		return nil, c.e.StartError
	}

	oldPath := c.Path
	oldEnv := c.Env

	if curExeErr != nil {
		// should be impossible due to check in CommandContext... but double check
		// here just in case.
		panic(errors.Annotate(curExeErr, "impossible").Err())
	}
	c.Path = curExe
	c.Env = append(c.Env, c.ms.GetInvocationEnvVar(c.e))

	return func() {
		c.Path = oldPath
		c.Env = oldEnv
	}, nil
}

func (c *Cmd) CombinedOutput() ([]byte, error) {
	closer, err := c.applyMock()
	if err != nil {
		return nil, err
	}
	defer closer()

	return c.Cmd.CombinedOutput()
}

func (c *Cmd) Output() ([]byte, error) {
	closer, err := c.applyMock()
	if err != nil {
		return nil, err
	}
	defer closer()

	return c.Cmd.Output()
}

func (c *Cmd) Run() error {
	closer, err := c.applyMock()
	if err != nil {
		return err
	}
	defer closer()

	return c.Cmd.Run()
}

func (c *Cmd) Start() error {
	closer, err := c.applyMock()
	if err != nil {
		return err
	}
	defer closer()

	return c.Cmd.Start()
}

// We don't need to emulate these; the native cmd impl should take care of it.
// func (c *Cmd) StderrPipe() (io.ReadCloser, error)
// func (c *Cmd) StdinPipe() (io.WriteCloser, error)
// func (c *Cmd) StdoutPipe() (io.ReadCloser, error)
// func (c *Cmd) String() string
// func (c *Cmd) Wait() error

// CommandContext behaves like "os/exec".CommandContext, except that it can be
// mocked via the "go.chromium.org/luci/common/exec/execmock" package.
func CommandContext(ctx context.Context, name string, arg ...string) *Cmd {
	ret := &Cmd{}
	ret.ms = execmock.GetState(ctx)
	if ret.ms == nil {
		// Non-test path
		ret.Cmd = exec.CommandContext(ctx, name, arg...)
	} else {
		if curExeErr != nil {
			ret.err = errors.Annotate(curExeErr, "cannot resolve os.Executable").Err()
			return ret
		}
		// We use curExe as the target executable because exec.CommandContext does
		// an implicit LookPath when `name` is non-absolute; If this is some binary
		// like "git" then CommandContext would do a LookPath "for real" even during
		// tests.
		//
		// We generate Path and Args as if they were resolved though, so that
		// programs can print them without unexpected output.
		ret.Cmd = exec.CommandContext(ctx, curExe)
		if filepath.Base(name) != name {
			ret.Cmd.Path = name
		} else {
			// In this branch we "did the LookPath", and Path is expected to be (some)
			// absolute path; We know this context contains test mocks, so make
			// something up here.
			if runtime.GOOS == "windows" {
				ret.Cmd.Path = filepath.Join(`C:\execmock\path`, name)
			} else {
				ret.Cmd.Path = filepath.Join(`/execmock/path`, name)
			}
		}
		ret.Cmd.Args = append([]string{name}, arg...)
	}
	return ret
}
