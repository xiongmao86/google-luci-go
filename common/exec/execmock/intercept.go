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

package execmock

import (
	"encoding/gob"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strconv"

	"go.chromium.org/luci/common/exec/internal/execmockctx"
)

// Variable for testing
var osExit = os.Exit

// Intercept must be called from TestMain like:
//
//	func TestMain(m *testing.M) {
//	  execmock.Intercept()
//	  // Call flag.Parse() here if TestMain uses flags.
//	  os.Exit(m.Run())
//	}
func Intercept() {
	if endpoint := os.Getenv(execServeEnvvar); endpoint != "" {
		// This is the mock subprocess invocation.

		// hide the envvar from the RunnerFunction for cleanliness purposes.
		if err := os.Unsetenv(execServeEnvvar); err != nil {
			panic(err)
		}

		rsp, err := http.Get(endpoint)
		if err != nil {
			panic(err)
		}
		defer func() {
			if err := rsp.Body.Close(); err != nil {
				panic(err)
			}
		}()

		runnerID, err := strconv.ParseUint(rsp.Header.Get(runnerIDHeader), 10, 64)
		if err != nil {
			panic(err)
		}

		runnerMu.Lock()
		runnerFn := runnerRegistry[runnerID]
		runnerMu.Unlock()

		if !runnerFn.IsValid() {
			panic(fmt.Sprintf("unknown runner id %d", runnerID))
		}

		runnerType := runnerFn.Type()

		input := reflect.New(runnerType.In(0)).Elem()
		dec := gob.NewDecoder(rsp.Body)
		if err := dec.DecodeValue(input); err != nil {
			panic(err)
		}

		results := runnerFn.Call([]reflect.Value{input})

		if runnerType.Out(0) != noneType {
			out, in := io.Pipe()
			go func() {
				if err := gob.NewEncoder(in).EncodeValue(results[0]); err != nil {
					panic(err)
				}
				if err := in.Close(); err != nil {
					panic(err)
				}
			}()

			rsp, err = http.Post(endpoint, "application/luci-execmock-gob", out)
			if err != nil {
				panic(err)
			}

			if _, err := io.ReadAll(rsp.Body); err != nil {
				panic(err)
			}
		}

		osExit(int(results[1].Int()))
	}

	// This is the real `go test` invocation.
	execmockctx.EnableMockingForThisProcess(createMockInvocation)
	startServer()
}
