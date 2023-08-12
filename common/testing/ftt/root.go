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

package ftt

import "testing"

// topLevel implements the package level Parallel/Run functions.
//
// Args:
//   - parallel indicates that this function will not block on call, but instead
//     will block at the end of the enclosing test (i.e. Go's `testing` packge
//     will block on it).
//   - testBuffer will cause all internally generated (i.e. by bdd itself)
//     t.Error/t.Fatal messages to be redirected to this buffer. This is to
//     allow bdd's own tests to evaluate if its logic around failing tests is
//     working properly.
func topLevel(name string, t *testing.T, cb func(*Test), parallel testKind, testBuffer *messageBufferForTest) {
	if cb == nil {
		return
	}

	t.Run(name, func(t *testing.T) {
		if parallel {
			t.Parallel()
		}

		if testBuffer != nil {
			defer testBuffer.handleFatalPanic()
		}

		cb(&Test{
			state: &state{
				rootCb:     cb,
				rootName:   name,
				testBuffer: testBuffer,
			},
			executionState: executingLeaf,
			T:              t,
		})
	})
}

// Parallel starts a new testing suite rooted in `cb` which will run in parallel
// with other sibling Parallel statements within the same test function.
func Parallel(name string, t *testing.T, cb func(*Test)) {
	topLevel(name, t, cb, true, nil)
}

// Run starts a new testing suite rooted in `cb` which will run
// immediately, blocking until `cb` completes.
func Run(name string, t *testing.T, cb func(*Test)) {
	topLevel(name, t, cb, false, nil)
}
