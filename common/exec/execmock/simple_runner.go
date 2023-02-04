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

// SimpleOpts is the options you can provide to Simple.Mock.
type SimpleOpts struct {
	// If true, fire off a goroutine to consume (and discard) all of Stdin.
	ConsumeStdin bool

	// If non-empty, fire off a goroutine to write this string to Stdout.
	Stdout string

	// If non-empty, fire off a goroutine to write this string to Stderr.
	Stderr string

	// Exit with this return code.
	ExitCode int
}

// Simple implements a very basic mock for executables which can read from
// stdin, write to stdout and stderr, and emit an exit code.
//
// Each of the I/O operations operates in a totally independent goroutine,
// and all of them must complete for the Runner to exit.
//
// Provide a nil `opts` to just have a mock which exits 0.
var Simple = Register(simpleMocker)

// simpleMocker is the RunnerFunction implementation for Simple.
func simpleMocker(opts SimpleOpts) (None, int) {
	var wg sync.WaitGroup

	if opts.ConsumeStdin {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ioutil.ReadAll(os.Stdin)
		}()
	}

	if opts.Stdout != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			os.Stdout.WriteString(opts.Stdout)
		}()
	}

	if opts.Stderr != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			os.Stderr.WriteString(opts.Stderr)
		}()
	}

	wg.Wait()
	return None{}, opts.ExitCode
}
