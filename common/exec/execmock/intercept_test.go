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
	"os"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
)

func TestIntercept(t *testing.T) {
	// Not setting t.Parallel() because this manipulates osExit, and
	// envvars.

	Convey(`Intercept`, t, func(c C) {
		var exitCode int
		realOsExit := os.Exit
		osExit = func(code int) {
			exitCode = code
		}
		defer func() {
			osExit = realOsExit
		}()
		oldEnvVal := os.Getenv(execServeEnvvar)
		So(os.Unsetenv(execServeEnvvar), ShouldBeNil)
		defer func() {
			c.So(os.Setenv(execServeEnvvar, oldEnvVal), ShouldBeNil)
		}()

		Convey(`does nothing without envvar`, func() {
			exitCode = -1234567
			Intercept()
			So(exitCode, ShouldEqual, -1234567)
		})

		/*
			Convey(`grabs a *Runner over http and executes its Main`, func() {
				exitCode = -1234567

				// we run a quick and dirty httptest server here to decouple this test
				// from the test of the 'real' server code in serve.go
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var runner Runner
					runner = SimpleRunner{ExitCode: 1234}
					if err := gob.NewEncoder(w).Encode(&runner); err != nil {
						panic(err)
					}
				}))
				defer srv.Close()
				os.Setenv(execServeEnvvar, srv.URL)

				Intercept()
				So(exitCode, ShouldEqual, 1234)
				So(os.Getenv(execServeEnvvar), ShouldEqual, "") // unset as side-effect
			})

			Convey(`works with mock service`, func() {
				ctx, closer := Init(context.Background())
				defer closer()

				// note: this isn't super clean because we never actually add this Entry
				// to the mockstate... however GetInvocationEnvVar doesn't actually care
				// about this.
				entry := NewEntry(SimpleRunner{ExitCode: 1337})
				keyVal := strings.Split(GetState(ctx).GetInvocationEnvVar(&entry), "=")
				os.Setenv(keyVal[0], keyVal[1])

				Intercept()

				So(exitCode, ShouldEqual, 1337)
			})
		*/
	})

}
