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
	"net/http"
	"os"
)

// Varible for testing
var osExit = os.Exit

// Intercept should be called from TestMain like:
//
//   func TestMain(m *testing.M) {
//     execmock.Intercept()
//     // Call flag.Parse() here if TestMain uses flags.
//     os.Exit(m.Run())
//   }
func Intercept() {
	if envValue := os.Getenv(execServeEnvvar); envValue != "" {
		// hide this from the Runner for cleanliness purposes
		os.Unsetenv(execServeEnvvar)
		req, err := http.Get(envValue)
		if err != nil {
			panic(err)
		}
		defer req.Body.Close()
		dec := gob.NewDecoder(req.Body)

		var runner Runner

		if err := dec.Decode(&runner); err != nil {
			panic(err)
		}

		osExit(runner.Main())
	}
}
