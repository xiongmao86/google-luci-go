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
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/system/environ"

	"go.chromium.org/luci/common/exec/internal/execmockctx"
)

var curExe, curExeErr = os.Executable()

// ErrUseConstructor is returned from methods of Cmd if the Cmd struct was
// created without using Command or CommandContext.
var ErrUseConstructor = errors.New("you must use Command or CommandContext to create a usable Cmd")

// Cmd behaves like an "os/exec".Cmd, except that it can be mocked using the
// "go.chromium.org/luci/common/exec/execmock" package.
//
// Must be created with Command or CommandContext.
//
// Mocking this Cmd allows the test program to substitute this Cmd invocation
// transparently with another, customized, subprocess.
type Cmd struct {
	// We embed the *Cmd without a field name so that users can drop in our struct
	// where they previously had an *"os/exec".Cmd with minimal code changes.
	*exec.Cmd

	// set to true in Command and CommandContext.
	safelyCreated bool

	// We store the original user-provided `name` for this Cmd in case we need to
	// fall back to passthrough mode.
	originalName string

	// mocker is only set if mocking is enabled for this process.
	mocker execmockctx.CreateMockInvocation

	// If mocked, this is a unique ID for this invocation. 0 means 'not mocked'.
	invocationID uint64

	// If this Cmd corresponds to a `chatty` invocation, this will be set and
	// buffer the combined stdout+stderr of the (mock) process.
	stdioBuf *bytes.Buffer
}

func (c *Cmd) applyMock() (restore func(), err error) {
	if !c.safelyCreated {
		c.Err = ErrUseConstructor
	}
	if c.Err != nil {
		return nil, c.Err
	}
	if c.mocker == nil {
		return func() {}, nil
	}

	invocation, err := c.mocker(execmockctx.NewMockCriteria(c.Cmd), &c.Cmd.Process)
	c.mocker = nil // we should never try to mock this Cmd again
	if err != nil {
		c.Err = err
		return nil, c.Err
	}
	if invocation == nil {
		// passthrough mode; we have to un-mock and possibly do a LookPath.
		c.Path = c.originalName
		if filepath.Base(c.Path) == c.Path {
			// NOTE: We don't want to use LookPath from this module's namespace to
			// prevent accidental overrides.
			lp, err := exec.LookPath(c.Path)
			if lp != "" {
				c.Path = lp
			}
			if err != nil {
				c.Err = err
			}
		}
		return func() {}, c.Err
	}

	c.invocationID = invocation.ID

	oldPath := c.Path
	oldEnv := c.Env

	sysEnv := environ.System()

	if invocation.Chatty {
		c.stdioBuf = bytes.NewBuffer(nil)
		if c.Stdout == nil {
			c.Stdout = c.stdioBuf
		} else {
			c.Stdout = io.MultiWriter(c.Stdout, c.stdioBuf)
		}
		if c.Stderr == nil {
			c.Stderr = c.stdioBuf
		} else {
			c.Stderr = io.MultiWriter(c.Stderr, c.stdioBuf)
		}

		fmt.Fprintf(os.Stderr, "execmock: Start(invocation=%d): %q\n", invocation.ID, c.Args)
		if c.Dir != "" {
			fmt.Fprintln(os.Stderr, "  cwd:", c.Dir)
		}
		if c.Env != nil {
			diffEnv := sysEnv.Clone()
			cmdEnv := environ.New(c.Env)
			_ = cmdEnv.Iter(func(k, v string) error {
				sysVal, sysHas := diffEnv.Lookup(k)
				if sysHas {
					if sysVal != v {
						fmt.Fprintf(os.Stderr, "  env~ %s=%s\n", k, v)
					}
				} else {
					fmt.Fprintf(os.Stderr, "  env+ %s=%s\n", k, v)
				}
				diffEnv.Remove(k)
				return nil
			})
			// diffEnv now contains envvars which aren't in cmdEnv
			_ = diffEnv.Iter(func(k, v string) error {
				fmt.Fprintf(os.Stderr, "  env- %s\n", k)
				return nil
			})
		}
	}

	if curExeErr != nil {
		// should be impossible due to check in CommandContext... but double check
		// here just in case.
		panic(errors.Annotate(curExeErr, "impossible").Err())
	}
	c.Path = curExe
	if c.Env == nil {
		c.Env = append(sysEnv.Sorted(), invocation.EnvVar)
	} else {
		c.Env = append(c.Env, invocation.EnvVar)
	}

	restore = func() {
		c.Path = oldPath
		c.Env = oldEnv
	}
	return
}

// CombinedOutput operates the same as "os/exec".Cmd.CombinedOutput.
func (c *Cmd) CombinedOutput() ([]byte, error) {
	stdoutSet := c.Stdout != nil
	stderrSet := c.Stderr != nil

	restore, err := c.applyMock()
	if err != nil {
		return nil, err
	}
	defer restore()

	if c.stdioBuf == nil {
		return c.Cmd.CombinedOutput()
	}

	// we can't use c.Cmd.CombinedOutput in chatty mode because they assert that
	// Stdout/Stderr aren't already set.
	//
	// However, in chatty mode we already have c.stdioBuf which will collect
	// exactly what we want for CombinedOutput anyway.
	if stdoutSet {
		return nil, errors.New("execmock: Stdout already set")
	}
	if stderrSet {
		return nil, errors.New("execmock: Stderr already set")
	}

	err = c.Cmd.Run()
	return c.stdioBuf.Bytes(), err
}

// Output operates the same as "os/exec".Cmd.Output.
func (c *Cmd) Output() ([]byte, error) {
	stdoutSet := c.Stdout != nil
	captureStderr := c.Cmd.Stderr == nil

	restore, err := c.applyMock()
	if err != nil {
		return nil, err
	}
	defer restore()
	defer c.maybeChattyWait()

	if c.stdioBuf == nil {
		return c.Cmd.Output()
	}

	// we can't use c.Cmd.Output in chatty mode because it asserts that Stdout is
	// not already set.
	//
	// Output will also, if stderr is unset, capture 32KB of output from stderr and
	// include it in the returned error. Unfortunately the implementation of this
	// is inaccessable outside the exec package. However, in this context the only
	// stderr we would be capturing is from a mocked execution of this command
	// anyway, so we can simplify a bit and just capture the whole thing.
	if stdoutSet {
		return nil, errors.New("execmock: Stdout already set")
	}

	stdoutBuf := &bytes.Buffer{}
	c.Cmd.Stdout = io.MultiWriter(c.Cmd.Stdout, stdoutBuf)

	var stderrBuf *bytes.Buffer
	if captureStderr {
		stderrBuf = &bytes.Buffer{}
		c.Cmd.Stderr = io.MultiWriter(c.Cmd.Stderr, stderrBuf)
	}

	err = c.Cmd.Run()
	if err != nil && captureStderr {
		if xerr, ok := err.(*exec.ExitError); ok {
			xerr.Stderr = stderrBuf.Bytes()
		}
	}

	return stdoutBuf.Bytes(), err
}

// Run operates the same as "os/exec".Cmd.Run.
func (c *Cmd) Run() error {
	restore, err := c.applyMock()
	if err != nil {
		return err
	}
	defer restore()
	defer c.maybeChattyWait()

	return c.Cmd.Run()
}

// Start operates the same as "os/exec".Cmd.Start.
func (c *Cmd) Start() error {
	restore, err := c.applyMock()
	if err != nil {
		return err
	}
	defer restore()

	return c.Cmd.Start()
}

// Wait operates the same as "os/exec".Cmd.Wait.
func (c *Cmd) Wait() error {
	defer c.maybeChattyWait()
	return c.Cmd.Wait()
}

func (c *Cmd) maybeChattyWait() {
	if c.ProcessState != nil && c.stdioBuf != nil {
		buf := c.stdioBuf
		c.stdioBuf = nil

		fmt.Fprintf(os.Stderr, "execmock: Wait(invocation=%d): %v\n", c.invocationID, c.ProcessState)
		for scn := bufio.NewScanner(buf); scn.Scan(); {
			fmt.Fprintf(os.Stderr, "  > %s\n", scn.Bytes())
		}
	}
}

// We don't need to emulate these; the native cmd impl should take care of it.
// func (c *Cmd) StderrPipe() (io.ReadCloser, error)
// func (c *Cmd) StdinPipe() (io.WriteCloser, error)
// func (c *Cmd) StdoutPipe() (io.ReadCloser, error)
// func (c *Cmd) String() string

func commandImpl(ctx context.Context, name string, arg []string, mkFn func(ctx context.Context, name string, arg ...string) *exec.Cmd) *Cmd {
	ret := &Cmd{safelyCreated: true, mocker: execmockctx.GetMockCreator(ctx)}
	if ret.mocker == nil {
		ret.Cmd = mkFn(ctx, name, arg...)
		return ret
	}

	ret.originalName = name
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
			ret.Cmd.Path = filepath.Join(`C:\execmock\PATH`, name)
		} else {
			ret.Cmd.Path = filepath.Join(`/execmock/PATH`, name)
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
