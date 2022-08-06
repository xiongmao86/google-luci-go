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
	"container/list"
	"context"
	"encoding/gob"
	"fmt"
	"net/http/httptest"
	"reflect"
	"sync"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/data/text/sequence"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/system/environ"
)

// An Entry represents:
//   * Patterns to match on (Args and Env)
//   * What to do when the Entry matches (Runner, StartError)
//     * With optional input data for the Runner.
//   * How many times to do it (Limit)
//
// These should always be constructed using the NewEntry or NewErrEntry
// functions in this package.
//
// When an Entry is complete, add it to the context with the `Add` method.
type Entry struct {
	Args sequence.Pattern

	Runner     Runner
	StartError error

	Env   map[string]sequence.Matcher
	Limit *int
}

type unsetMatcher struct{}

var _ sequence.Matcher = unsetMatcher{}

func (unsetMatcher) Matches(txt string) bool { panic("do not call unsetMatcher.Matches") }

// NewEntry makes a new Entry given a pattern of args to match.
//
// Any execution which matches this Entry will run `runner` in a subprocess.
func NewEntry(runner Runner) Entry {
	return Entry{Runner: runner}
}

// NewErrEntry makes a new Entry which will return the given error when the
// application attempts to start a matching executable.
func NewErrEntry(err error) Entry {
	return Entry{StartError: err}
}

// WithArgs returns a new Entry with the Args populated by `argPattern`.
//
// `argPattern` follows the same rules that
// go.chromium.org/luci/common/data/text/sequence.NewPattern uses, namely:
//
// Tokens can be:
//   * "/a regex/" - A regular expression surrounded by slashes.
//   * "..." - An Ellipsis which matches any number of sequence entries.
//   * "^" at index 0 - Zero-width matches at the beginning of the sequence.
//   * "$" at index -1 - Zero-width matches at the end of the sequence.
//   * "=string" - Literally match anything after the "=". Allows escaping
//     special strings, e.g. "=/regex/", "=...", "=^", "=$", "==something".
//   * "any other string" - Literally match without escaping.
//
// Panics if `argPattern` is invalid.
func (e Entry) WithArgs(argPattern ...string) (ret Entry) {
	ret = e
	var err error
	ret.Args, err = sequence.NewPattern(argPattern...)
	if err != nil {
		panic(err)
	}
	return ret
}

// WithEnv returns a new Entry with the Env populated by `envPattern`.
//
// varName is the environment variable name (which will be matched exactly), and
// valuePattern is either:
//   * "/a regex/" - A regular expression surrounded by slashes.
//   * "!" - An indicator that this envvar should be unset.
//   * "=string" - Literally match anything after the "=". Allows escaping
//     regex strings, e.g. "=/regex/", "==something".
//   * "any other string" - Literally match without escaping.
func (e Entry) WithEnv(varName, valuePattern string) (ret Entry) {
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

	env := make(map[string]sequence.Matcher, len(e.Env)+1)
	for k, v := range e.Env {
		env[k] = v
	}
	env[varName] = pat

	ret = e
	ret.Env = env
	return
}

// WithLimit returns a copy of this Entry with a limit applied.
//
// Once a Entry has been used a `limit` number of times, it's no
// longer considered a match when new execs happen.
//
// If `limit` is <= 0, the limit (if any) is removed from the returned
// Entry.
func (e Entry) WithLimit(limit int) (ret Entry) {
	ret = e
	if limit <= 0 {
		ret.Limit = nil
	} else {
		ret.Limit = &limit
	}
	return ret
}

// Add will add this Entry to the context.
//
// This assumes that `Init` has already been called on this context.
//
// After adding this to the context, the next exec call which matches this Entry
// (and no previously-added Entries) will use the action configured in this
// Entry.
func (e Entry) Add(ctx context.Context) {
	if e.Runner == nil && e.StartError == nil {
		panic(errors.New("cannot have an execmock.Entry with neither Runner and StartError"))
	}
	if e.Runner != nil && e.StartError != nil {
		panic(errors.New("cannot have an execmock.Entry with both Runner and StartError"))
	}

	ms, _ := ctx.Value(&ctxKey).(*MockState)
	if ms == nil {
		panic(errors.New("cannot add execmock: call Init() first"))
	}

	if e.Runner != nil {
		name := gobName(e.Runner)
		registeredNamesMu.RLock()
		has := registeredNames.Has(name)
		registeredNamesMu.RUnlock()

		if !has {
			panic(errors.Reason("Runner %T hasn't been registered with RegisterRunner", e.Runner))
		}
	}

	ms.mu.Lock()
	defer ms.mu.Unlock()
	ms.mocks.PushBack(&e)
}

func (e Entry) matches(mc MockCriteria) bool {
	if !e.Args.In(mc.Args...) {
		return false
	}

	if len(e.Env) == 0 {
		return true
	}

	envMap := environ.New(mc.Env)
	for k, m := range e.Env {
		if (m == unsetMatcher{}) {
			if _, ok := envMap.Lookup(k); ok {
				return false
			}
		} else if !m.Matches(envMap.Get(k)) {
			return false
		}
	}
	return true
}

// A Runner represents a runnable object.
//
// If you want this Runner to have additional inputs, they should be public
// fields (i.e. gob-encodable) on the Runner implementation.
type Runner interface {
	Main() (retcode int)
}

// MockCriteria is what execmock uses to look up Entries.
type MockCriteria struct {
	Args []string
	Env  []string
}

// MockState is initialized in a context using the Init function.
//
// This holds the list of all active Entries in this context which could be used
// to satisfy a mockable exec.
type MockState struct {
	mu sync.Mutex

	mocks  *list.List
	misses []MockCriteria

	invocationMu    sync.Mutex
	invocationID    int
	invocationInput map[int]*Entry

	server *httptest.Server
}

// GetEntry returns the Entry (or nil) which matches the provided MockCriteria.
//
// Note that this mutates MockState; If a matching Entry is found and it has
// a Limit configured, this will decrement the limit and possibly remove the
// Entry from MockState's internal implementation.
//
// If no matching Entry is found, mc is added to the list of misses.
func (ms *MockState) GetEntry(mc MockCriteria) *Entry {
	ms.mu.Lock()
	defer ms.mu.Unlock()

	for item := ms.mocks.Front(); item != nil; item.Next() {
		ent := item.Value.(*Entry)
		if ent.matches(mc) {
			if ent.Limit != nil {
				*ent.Limit--
				if *ent.Limit == 0 {
					ms.mocks.Remove(item)
				}
			}
			return ent
		}
	}
	ms.misses = append(ms.misses, mc)
	return nil
}

var ctxKey = "context key for holding a *MockState"

// Init adds a MockState to the context, which indicates that this context
// should mock new exec calls using it.
//
// Panics if `ctx` has already been initialized for execmock.
func Init(ctx context.Context) (context.Context, func()) {
	ms, _ := ctx.Value(&ctxKey).(*MockState)
	if ms != nil {
		panic(errors.New("execmock.Init: double mock state initialization in context"))
	}
	ms = &MockState{mocks: list.New()}
	ms.startServer()
	return context.WithValue(ctx, &ctxKey, ms), ms.server.Close
}

// ResetState clears the mock state in `ctx` and returns any unused Entries.
//
// This can be useful after consuming mocks to log or assert which Entries are
// left-over.
func ResetState(ctx context.Context) (unusedEntries []*Entry, misses []MockCriteria) {
	ms, _ := ctx.Value(&ctxKey).(*MockState)
	if ms == nil {
		panic(errors.New("cannot add execmock: call Init() first"))
	}

	ms.mu.Lock()
	defer ms.mu.Unlock()
	misses = ms.misses
	ms.misses = nil

	numMocks := ms.mocks.Len()

	if numMocks == 0 {
		return
	}

	unusedEntries = make([]*Entry, 0, numMocks)
	for itm := ms.mocks.Front(); itm != nil; itm = itm.Next() {
		unusedEntries = append(unusedEntries, itm.Value.(*Entry))
	}
	ms.mocks.Init()

	return
}

// GetState returns the MockState installed into this context via Init()
func GetState(ctx context.Context) *MockState {
	ms, _ := ctx.Value(&ctxKey).(*MockState)
	return ms
}

// gobName computes the serializable name for the Runner type.
//
// This is copied from gob.Register, minus the bug documented there.
func gobName(value interface{}) string {
	// Default to printed representation for unnamed types
	rt := reflect.TypeOf(value)
	name := rt.String()

	// But for named types (or pointers to them), qualify with import path (but see inner comment).
	// Dereference one pointer looking for a named type.
	star := ""
	if rt.Name() == "" {
		if pt := rt; pt.Kind() == reflect.Ptr {
			star = "*"
			// This is intentionally different from gob.Register.
			// See the comment there for why.
			rt = pt.Elem()
		}
	}
	if rt.Name() != "" {
		if rt.PkgPath() == "" {
			name = fmt.Sprintf("%s%s", star, rt.Name())
		} else {
			name = fmt.Sprintf("%s%s.%s", star, rt.PkgPath(), rt.Name())
		}
	}
	return name
}

var registeredNamesMu sync.RWMutex
var registeredNames = stringset.New(10)

// RegisterRunner must be called for all Runner implementations in order to
// allow them to be GoB-encoded.
//
// Should be called from an `init()` function in the module defining the Runner
// type. In particular this must be called in such a way that other instances
// of this executable register the same types.
//
// Example:
//
//   var _ = RegisterRunner(&MyRunnerImpl{})
//
// Returns the type name of `r`, though this is just to satisfy the go compiler
// to allow it to be used in the context of a module level `var` assignment per
// the example above.
func RegisterRunner(r Runner) string {
	name := gobName(r)

	registeredNamesMu.Lock()
	defer registeredNamesMu.Unlock()

	if registeredNames.Has(name) {
		panic(errors.Reason("cannot register %q twice", name))
	}
	registeredNames.Add(name)

	gob.RegisterName(name, r)
	return name
}
