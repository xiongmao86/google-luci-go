package convey

import "testing"

// topLevel implements the package level Convey{,Now} functions.
//
// Args:
//   - Parallel indicates that this function will not block on call, but instead
//     will block at the end of the enclosing test (i.e. Go's `testing` packge
//     will block on it).
//   - testBuffer will cause all internally generated (i.e. by bdd itself)
//     t.Error/t.Fatal messages to be redirected to this buffer. This is to
//     allow bdd's own tests to evaluate if its logic around failing tests is
//     working properly.
func topLevel(name string, t *testing.T, cb func(*Test), parallel bool, testBuffer *messageBufferForTest) {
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

// Convey starts a new testing suite rooted in `cb` which will run in parallel
// with other sibling Convey statements within the same test function.
//
// Use this at the very top level
func That(name string, t *testing.T, cb func(*Test)) {
	topLevel(name, t, cb, true, nil)
}

// Convey starts a new testing suite rooted in `cb` which will run immediately,
// blocking until `cb` completes.
func Immediately(name string, t *testing.T, cb func(*Test)) {
	topLevel(name, t, cb, false, nil)
}
