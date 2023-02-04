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

package execmock

import (
	"bytes"
	"context"
	"encoding/gob"
	"fmt"
	"os"
	"reflect"
	"sync"

	"go.chromium.org/luci/common/data/text/sequence"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/exec/internal/execmockctx"
	"go.chromium.org/luci/common/system/environ"
)

// A Mocker allows you to create mocks for a RunnerFunction, or to create mocks
// for a 'Start error' (via MockStartError).
//
// Mockers are immutable, and by default a Mock would apply to ALL commands. You
// can create derivative Mockers using the With methods, which will only apply
// to commands matching that criteria.
//
// Once you have constructed the filter you want, call Mock to actually add
// a filtered mock into the context, supplying any input data your
// RunnerFunction needs (in the case of a Start error, this would be the error
// that will be returned from Command.Start()).
type Mocker[In any, Out any] interface {
	// WithArgs will return a new Mocker which only applies to commands whose
	// argument list matches `argPattern`.
	//
	// Using this multiple times will require a command to match ALL given patterns.
	//
	// `argPattern` follows the same rules that
	// go.chromium.org/luci/common/data/text/sequence.NewPattern uses, namely:
	//
	// Tokens can be:
	//   - "/a regex/" - A regular expression surrounded by slashes.
	//   - "..." - An Ellipsis which matches any number of sequence entries.
	//   - "^" at index 0 - Zero-width matches at the beginning of the sequence.
	//   - "$" at index -1 - Zero-width matches at the end of the sequence.
	//   - "=string" - Literally match anything after the "=". Allows escaping
	//     special strings, e.g. "=/regex/", "=...", "=^", "=$", "==something".
	//   - "any other string" - Literally match without escaping.
	//
	// Panics if `argPattern` is invalid.
	WithArgs(argPattern ...string) Mocker[In, Out]

	// WithEnv will return a new Mocker which only applies to commands which
	// include an environment variable `varName` which matches `valuePattern`.
	//
	// Using this multiple times will require a command to match ALL the given
	// restrictions (even within the same `varName`).
	//
	// varName is the environment variable name (which will be matched exactly), and
	// valuePattern is either:
	//   - "/a regex/" - A regular expression surrounded by slashes.
	//   - "!" - An indicator that this envvar should be unset.
	//   - "=string" - Literally match anything after the "=". Allows escaping
	//     regex strings, e.g. "=/regex/", "==something".
	//   - "any other string" - Literally match without escaping.
	WithEnv(varName, valuePattern string) Mocker[In, Out]

	// WithLimit will restrict the number of times a Mock from this Mocker can
	// be used.
	//
	// After that many usages, the Mock will become inactive and won't match any
	// new executions.
	//
	// Calling WithLimit replaces the current limit.
	// Calling WithLimit(0) will remove the limit.
	WithLimit(limit uint64) Mocker[In, Out]

	// Mock adds a new mocker in the context, and returns the corresponding
	// Uses struct which will allow your test to see how many times this mock
	// was used, and what outputs it produced.
	//
	// Any execution which matches this Entry will run this Mocker's associated
	// RunnerFunction in a subprocess with the data `indata`.
	//
	// Supplying multiple input values will panic.
	// Supplying no input values will use a default-constructed In (esepically
	// useful for None{}).
	Mock(ctx context.Context, indata ...In) *Uses[Out]
}

type execMocker[In any, Out any] struct {
	runnerID uint64

	isErrorMock   bool
	isPassthrough bool

	f filter
}

func (e *execMocker[In, Out]) Mock(ctx context.Context, indatas ...In) *Uses[Out] {
	if len(indatas) > 1 {
		panic("Mock only accepts a single input")
	}

	var indata In
	if len(indatas) > 0 {
		indata = indatas[0]
	}

	if e.isErrorMock {
		// who needs partial template specialization :| ...
		err, ok := any(indata).(error)
		if !ok {
			panic(fmt.Errorf("impossible: isErrorMock used with non-error In type: %T", indata))
		}
		return addMockEntry[Out](ctx, &e.f, &input{
			startError: err,
		})
	}

	if e.isPassthrough {
		return addMockEntry[Out](ctx, &e.f, nil)
	}

	buf := bytes.NewBuffer(nil)
	if err := gob.NewEncoder(buf).Encode(indata); err != nil {
		panic(err)
	}
	return addMockEntry[Out](ctx, &e.f, &input{
		runnerID: e.runnerID,
		encoded:  buf.Bytes(),
	})
}

func (e *execMocker[In, Out]) WithArgs(argPattern ...string) Mocker[In, Out] {
	seq, err := sequence.NewPattern(argPattern...)
	if err != nil {
		panic(err)
	}

	ret := *e

	ret.f.argFilters = make([]sequence.Pattern, len(e.f.argFilters), len(e.f.argFilters)+1)
	copy(ret.f.argFilters, e.f.argFilters)
	ret.f.argFilters = append(ret.f.argFilters, seq)

	return &ret
}

func (e *execMocker[In, Out]) WithEnv(varName, valuePattern string) Mocker[In, Out] {
	var pat sequence.Matcher
	if valuePattern == "!" {
		pat = unsetMatcher{}
	} else {
		var err error
		pat, err = sequence.ParseRegLiteral(valuePattern)
		if err != nil {
			panic(err)
		}
	}

	ret := *e

	e.f.envFilters = make(map[string][]sequence.Matcher, len(e.f.envFilters)+1)
	e.f.envFilters[varName] = append(e.f.envFilters[varName], pat)

	return &ret
}

func (e *execMocker[In, Out]) WithLimit(limit uint64) Mocker[In, Out] {
	ret := *e
	ret.f.limit = limit
	return &ret
}

// MockStartError allows you to mock any execution with an error which will be
// returned from Start() (i.e. no process will actually run).
//
// This can be used to return exec.ErrNotFound from a given invocation, or any
// other error (e.g. bad executable file, or whatever you like).
var MockStartError Mocker[error, None] = &execMocker[error, None]{isErrorMock: true}

// Passthrough will make any matching commands just do normal, un-mocked,
// execution.
var Passthrough Mocker[None, None] = &execMocker[None, None]{isPassthrough: true}

// Uses is used to collect uses of a particular mock (Runner + input data).
//
// Your test code can interrogate this object after running your code-under-test
// to determine how many times the corresponding mock entry was used, what
// sub-processes were actually launched (and handles to those processes for your
// test to signal/read/etc.), and, if those sub-processes finished, what `Out`
// data did they return.
type Uses[Out any] struct {
	mu sync.Mutex

	uses []*Usage[Out]
}

type usage interface {
	setOutput([]byte)
}

type uses interface {
	len() int
	addUsage(*execmockctx.MockCriteria, **os.Process) usage
}

func (u *Uses[Out]) len() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(u.uses)
}

func (u *Uses[Out]) addUsage(mc *execmockctx.MockCriteria, proc **os.Process) usage {
	u.mu.Lock()
	defer u.mu.Unlock()
	ret := &Usage[Out]{
		Args: mc.Args,
		Env:  mc.Env,

		proc:          proc,
		outputWritten: make(chan struct{}),
	}
	if reflect.TypeOf((*Out)(nil)).Elem() == noneType {
		// if Out == None, close the outputWritten channel immediately, since we
		// should not be calling setOutput.
		close(ret.outputWritten)
	}
	u.uses = append(u.uses, ret)
	return ret
}

// Get retrieves a snapshot of the current Usages.
func (u *Uses[Out]) Get() []*Usage[Out] {
	u.mu.Lock()
	defer u.mu.Unlock()
	ret := make([]*Usage[Out], len(u.uses))
	copy(ret, u.uses)
	return ret
}

var ErrNoOutput = errors.New("sub-process did not write an output")
var ErrProcessNotStarted = errors.New("sub-process did not start yet")

// Usage represents a single `hit` for a given mock.
type Usage[Out any] struct {
	// Args and Env are the exact Args and Env of the Cmd which matched this mock.
	Args []string
	Env  environ.Env

	proc **os.Process

	mu            sync.Mutex
	outputWritten chan struct{}
	output        Out
	outputErr     error
}

// GetPID returns the process ID associated with this usage (i.e. the mock
// Process)
//
// NOTE: This is NOT thread-safe; Due to the way that the stdlib exec library
// works with regard to populating Cmd.Process, you must ensure that you only
// call this from a thread which was sequential with the thread which called
// Cmd.Start() (or Run() or CombinedOutput()).
//
// If this Usage is from a MockError invocation, this will always return nil.
//
// Returns 0 if the process is not started.
func (u *Usage[Out]) GetPID() int {
	p := *u.proc
	if p != nil {
		return p.Pid
	}
	return 0
}

// Signal sends a signal to the mock process.
//
// NOTE: This is NOT thread-safe; Due to the way that the stdlib exec library
// works with regard to populating Cmd.Process, you must ensure that you only
// call this from a thread which was sequential with the thread which called
// Cmd.Start() (or Run() or CombinedOutput()).
//
// If this Usage is from a MockError invocation, this will always return an
// error.
func (u *Usage[Out]) Signal(sig os.Signal) error {
	p := *u.proc
	if p != nil {
		return p.Signal(sig)
	}
	return ErrProcessNotStarted
}

// Kill kills mock process (usually by sending SIGKILL).
//
// NOTE: This is NOT thread-safe; Due to the way that the stdlib exec library
// works with regard to populating Cmd.Process, you must ensure that you only
// call this from a thread which was sequential with the thread which called
// Cmd.Start() (or Run() or CombinedOutput()).
//
// If this Usage is from a MockError invocation, this will always return an
// error.
func (u *Usage[Out]) Kill() error {
	p := *u.proc
	if p != nil {
		return p.Kill()
	}
	return ErrProcessNotStarted
}

func (u *Usage[Out]) setOutput(data []byte) {
	u.mu.Lock()
	defer u.mu.Unlock()

	u.outputErr = gob.NewDecoder(bytes.NewReader(data)).Decode(&u.output)
	close(u.outputWritten)
}

// GetOutput will block until the process writes output data (or until the
// provided context ends), and return the Out value written by the sub-process
// (if any).
//
// If this is Usage[None] then this returns (nil, nil)
//
// NOTE: This is NOT thread-safe (see GetProcess). If this is called before the
// Process has been set, this returns ErrProcessNotStarted.
//
// Possible errors:
//   - ErrNoOutput if the sub-process did not write an Out value.
//   - ctx.Err() if `ctx` is Done.
//   - errors which occured when reading the output from the sub-process.
func (u *Usage[Out]) GetOutput(ctx context.Context) (value Out, err error) {
	select {
	case <-ctx.Done():
		err = ctx.Err()
		return
	case <-u.outputWritten:
	}

	u.mu.Lock()
	defer u.mu.Unlock()
	return u.output, u.outputErr
}
