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
	"os"
	"sync"

	"go.chromium.org/luci/common/data/text/sequence"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/exec/internal/execmockctx"
	"go.chromium.org/luci/common/system/environ"
)

type unsetMatcher struct{}

var _ sequence.Matcher = unsetMatcher{}

func (unsetMatcher) Matches(txt string) bool { panic("do not call unsetMatcher.Matches") }

type filter struct {
	argFilters []sequence.Pattern
	envFilters map[string][]sequence.Matcher
	limit      uint64
}

func (f filter) matches(mc *execmockctx.MockCriteria) (match bool) {
	for _, pat := range f.argFilters {
		if !pat.In(mc.Args...) {
			return false
		}
	}
	for key, matchers := range f.envFilters {
		for _, mch := range matchers {
			if _, mustBeUnset := mch.(unsetMatcher); mustBeUnset {
				if _, ok := mc.Env.Lookup(key); ok {
					return false
				}
			} else {
				val, ok := mc.Env.Lookup(key)
				if !ok {
					return false
				}
				if !mch.Matches(val) {
					return false
				}
			}
		}
	}
	return true
}

type mockEntry struct {
	uses uses

	inputData *input

	f *filter
}

func (me *mockEntry) matches(mc *execmockctx.MockCriteria, proc **os.Process) (match bool, lastUse bool, usage usage) {
	match = me.f.matches(mc)
	if match {
		usage = me.uses.addUsage(mc, proc)
		if me.f.limit > 0 && uint64(me.uses.len()) >= uint64(me.f.limit) {
			lastUse = true
		}
	}
	return
}

// mockState is stored in a context; It holds all of the mock entries that the
// user's test set in the context, and it can be interrogated by the user test
// to list all the missed MockCriteria at the end of the test.
//
// Tests will populate the mockState with all of the mock entries.
type mockState struct {
	mu     sync.Mutex
	mocks  *list.List
	misses []*MockCriteria
}

func addMockEntry[Out any](ctx context.Context, f *filter, i *input) *Uses[Out] {
	u := &Uses[Out]{}

	state := mustGetState(ctx)

	me := &mockEntry{uses: u, inputData: i, f: f}

	state.mu.Lock()
	defer state.mu.Unlock()
	state.mocks.PushBack(me)

	return u
}

// createMockInvocation is the main way that execmock interacts with both the
// global state as well as the state in the context.
func createMockInvocation(ctx context.Context, mc *execmockctx.MockCriteria, proc **os.Process) (string, error) {
	state := getState(ctx)
	if state == nil {
		return "", errors.Annotate(execmockctx.ErrNoMatchingMock, "%s", mc).Err()
	}

	state.mu.Lock()
	defer state.mu.Unlock()

	for item := state.mocks.Front(); item != nil; item.Next() {
		ent := item.Value.(*mockEntry)
		matches, lastUse, usage := ent.matches(mc, proc)
		if matches {
			if lastUse {
				state.mocks.Remove(item)
			}
			if ent.inputData == nil {
				return "", nil
			}
			if err := ent.inputData.startError; err != nil {
				return "", err
			}
			envvar := registerInvocation(ent.inputData, usage.setOutput)
			return envvar, nil
		}
	}
	state.misses = append(state.misses, mcFromInternal(mc))

	return "", errors.Annotate(execmockctx.ErrNoMatchingMock, "%s", mc).Err()
}

// MockCriteria are the parameters from a Command used to match an ExecMocker
type MockCriteria struct {
	Args []string
	Env  environ.Env
}

func mcFromInternal(imc *execmockctx.MockCriteria) *MockCriteria {
	return &MockCriteria{
		Args: append([]string(nil), imc.Args...),
		Env:  imc.Env.Clone(),
	}
}

// ResetState returns the list of missed MockCriteria (i.e. commands which
// didn't match any Mocks) and resets the state in `ctx` (wipes all existing
// Mock entries, misses, etc.)
func ResetState(ctx context.Context) []*MockCriteria {
	state := mustGetState(ctx)
	state.mu.Lock()
	defer state.mu.Unlock()

	ret := state.misses
	state.mocks = list.New()
	state.misses = nil

	return ret
}

var stateCtxKey = "context key for holding a *mockState"

func getState(ctx context.Context) *mockState {
	stateI := ctx.Value(&stateCtxKey)
	if stateI == nil {
		return nil
	}

	state, ok := stateI.(*mockState)
	if !ok {
		panic("impossible: execmock context key holds wrong type")
	}
	return state
}

func mustGetState(ctx context.Context) *mockState {
	state := getState(ctx)
	if state == nil {
		panic("execmock: No MockState: Use execmock.Init on context first.")
	}
	return state
}

// Init adds a mockState to the context, which indicates that this context
// should mock new exec calls using it.
//
// Panics if `ctx` has already been initialized for execmock.
func Init(ctx context.Context) context.Context {
	if getState(ctx) != nil {
		panic(errors.New("execmock.Init: called twice on the same context"))
	}
	return context.WithValue(ctx, &stateCtxKey, &mockState{mocks: list.New()})
}
