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
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
)

// execServeEnvvar is the environment variable used for launching the execmock
// subprocess.
//
// Its value will be an http endpoint like:
//
//	http://localhost:????/<invocation_id>
//
// Which will serve a single GET to obtain the Runner id and invocation (input)
// data.
const execServeEnvvar = "LUCI_EXECMOCK_CTX"

const runnerIDHeader = "X-LUCI-execmock-runnerID"

type input struct {
	runnerID   uint64
	encoded    []byte
	startError error
}

var server struct {
	mu sync.Mutex

	url string

	invocationID uint64
	inputs       map[uint64]*input
	outputs      map[uint64]func([]byte)
}

func startServer() {
	server.inputs = map[uint64]*input{}
	server.outputs = map[uint64]func([]byte){}

	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		invoID, err := strconv.ParseUint(strings.Trim(r.URL.Path, "/"), 10, 64)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, "Bad URL: %s", err)
			return
		}

		switch r.Method {
		case http.MethodGet:
			server.mu.Lock()
			input := server.inputs[invoID]
			delete(server.inputs, invoID)
			server.mu.Unlock()

			if input.encoded == nil {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprintf(w, "Bad invocation ID: %d", invoID)
				return
			}

			w.Header().Add(runnerIDHeader, strconv.FormatUint(input.runnerID, 10))
			if _, err := w.Write(input.encoded); err != nil {
				panic(err)
			}

		case http.MethodPost:
			server.mu.Lock()
			outfn := server.outputs[invoID]
			delete(server.outputs, invoID)
			server.mu.Unlock()

			if outfn == nil {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprintf(w, "Bad invocation ID: %d", invoID)
				return
			}

			raw, err := io.ReadAll(r.Body)
			if err != nil {
				panic(err)
			}
			outfn(raw)

		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			fmt.Fprintf(w, "Bad method")
		}
	}))
	server.url = s.URL
}

// GetInvocationEnvVar registers an invocation and returns an environment
// variable which can be set for a subprocess which calls `Intercept()`.
func registerInvocation(input *input, outputFn func([]byte)) string {
	server.mu.Lock()
	defer server.mu.Unlock()

	server.invocationID++
	id := server.invocationID

	server.inputs[id] = input
	server.outputs[id] = outputFn

	return fmt.Sprintf("%s=%s/%d", execServeEnvvar, server.url, id)
}
