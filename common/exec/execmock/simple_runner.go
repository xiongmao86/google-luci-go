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
	"io/ioutil"
	"os"
	"sync"
)

// SimpleRunner is a very basic Runner impementation which can be used for
// simple executable mocks.
//
// Each of the I/O operations operates in a totally independent goroutine,
// and all of them must complete for the Runner to exit.
type SimpleRunner struct {
	// If true, fire off a goroutine to consume (and discard) all of Stdin.
	ConsumeStdin bool

	// If non-empty, fire off a goroutine to write this string to Stdout.
	Stdout string

	// If non-empty, fire off a goroutine to write this string to Stderr.
	Stderr string

	// Exit with this return code.
	ExitCode int
}

var _ = RegisterRunner(SimpleRunner{})

// Main implements the Runner interface.
func (s SimpleRunner) Main() int {
	var wg sync.WaitGroup

	if s.ConsumeStdin {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ioutil.ReadAll(os.Stdin)
		}()
	}

	if s.Stdout != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			os.Stdout.WriteString(s.Stdout)
		}()
	}

	if s.Stderr != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			os.Stderr.WriteString(s.Stderr)
		}()
	}

	wg.Wait()
	return s.ExitCode
}
