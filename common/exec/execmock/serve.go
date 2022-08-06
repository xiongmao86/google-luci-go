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
	"encoding/gob"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
)

// execServeEnvvar is the environment variable used for launching the execmock
// subprocess.
//
// Its value will be an http endpoint like:
//
//   http://localhost:????/<invocation_id>
//
// Which will serve a single GET to obtain the Runner id and invocation (input)
// data.
const execServeEnvvar = "LUCI_EXECMOCK_CTX"

func (ms *MockState) startServer() {
	ms.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		invoID, err := strconv.Atoi(strings.Trim(r.URL.Path, "/"))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, "Bad URL: %s", err)
			return
		}

		switch r.Method {
		case http.MethodGet:
			ms.invocationMu.Lock()
			e := ms.invocationInput[invoID]
			delete(ms.invocationInput, invoID)
			ms.invocationMu.Unlock()

			if e == nil {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprintf(w, "Bad invocation ID: %d", invoID)
				return
			}
			enc := gob.NewEncoder(w)
			if err := enc.Encode(&e.Runner); err != nil {
				panic(err)
			}

		// TODO(iannucci): support POST for output data?

		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			fmt.Fprintf(w, "Bad method")
		}
	}))
}

// GetInvocationEnvVar registers an invocation and returns an environment
// variable which can be set for a subprocess which calls `Intercept()`.
func (ms *MockState) GetInvocationEnvVar(e *Entry) string {
	ms.invocationMu.Lock()
	defer ms.invocationMu.Unlock()

	ms.invocationID++
	id := ms.invocationID

	if ms.invocationInput == nil {
		ms.invocationInput = map[int]*Entry{}
	}
	ms.invocationInput[id] = e
	return fmt.Sprintf("%s=%s/%d", execServeEnvvar, ms.server.URL, id)
}
