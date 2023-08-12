// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package ftt

import (
	"errors"
	"fmt"
	"sync"
)

type stringTree map[string]stringTree

type syncStringTree struct {
	mu   sync.Mutex
	tree stringTree
}

func (s stringTree) add(seq []string) (exists bool) {
	if len(seq) == 0 {
		panic("stringTree.add called with empty s")
	}

	cur, exists := s[seq[0]]
	if len(seq) == 1 {
		if !exists {
			s[seq[0]] = nil
		}
		return
	}

	if cur == nil {
		cur = stringTree{}
		s[seq[0]] = cur
	}

	return cur.add(seq[1:])
}

func (s *syncStringTree) add(target []string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tree == nil {
		s.tree = stringTree{}
	}
	return s.tree.add(target)
}

type messageBufferEntry struct {
	// methodName is the like Error, Errorf, Log, etc.
	methodName string
	// message is the rendered string message.
	message string
}

var errFailSentinel = errors.New("ftt 'FailNow' emulation; should only be seen in ftt's own tests")

// during tests for ftt itself, this buffers all messages/test failures.
type messageBufferForTest struct {
	absorbAllPanics bool

	mu sync.Mutex

	// true iff Fatal or Fatalf was called.
	fatal bool

	buf            []messageBufferEntry
	absorbedPanics []any
}

func (m *messageBufferForTest) Error(args ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.buf = append(m.buf, messageBufferEntry{"Error", fmt.Sprint(args...)})
}

func (m *messageBufferForTest) Errorf(format string, args ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.buf = append(m.buf, messageBufferEntry{"Errorf", fmt.Sprintf(format, args...)})
}

func (m *messageBufferForTest) Fatal(args ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.buf = append(m.buf, messageBufferEntry{"Fatal", fmt.Sprint(args...)})
	m.fatal = true
	panic(errFailSentinel)
}

func (m *messageBufferForTest) Fatalf(format string, args ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.buf = append(m.buf, messageBufferEntry{"Fatalf", fmt.Sprintf(format, args...)})
	m.fatal = true
	panic(errFailSentinel)
}

func (m *messageBufferForTest) handleFatalPanic() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.fatal {
		return
	}

	p := recover()
	if p == nil {
		return
	}
	if p == errFailSentinel {
		m.buf = append(m.buf, messageBufferEntry{
			"FailNow", "Recovered internal errFailSentinel",
		})
		return
	}

	m.buf = append(m.buf, messageBufferEntry{
		"PANIC", "Unknown error recovered in handleFatalPanic; there is a bug.",
	})

	if m.absorbAllPanics {
		m.absorbedPanics = append(m.absorbedPanics, p)
	} else {
		panic(p)
	}
}

// state is shared between all subtests suites which stem from the same root
// Parallel or Run invocation.
type state struct {
	rootCb    func(*Test)
	rootName  string
	testNames syncStringTree

	// if non-nil, ftt's own calls to t.Log, t.Error, t.Fatal, etc. are redirected
	// here.
	//
	// In the case of t.Fatal, the helper on will panic with errFailSentinel
	// rather than calling t.FailNow.
	//
	// The goal is that we should be able to use all `testing` functionality,
	// including code coverage metrics for ftt itself, to test ftt... but this
	// also means that we cannot call the real t.XXX functions, because they would
	// make the ftt tests fail.
	testBuffer *messageBufferForTest
}
