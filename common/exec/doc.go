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

// Package exec is intended to be a drop-in replacement for "os/exec"
// which allows tests to trivially mock subprocess invocations.
//
// In your production code, simply use this package instead of "os/exec".
// This also means that you need to use CommandContext (rather than Command),
// but otherwise your existing code should be able to remain the same.
//
// In your test, do:
//
//   import "go.chromium.org/luci/common/exec/execmock"
//
//
//   type MyRunner struct {
//     // You can have custom parameters here as long as they follow the rules
//     // stated in "encoding/gob".
//     Parameter string
//   }
//
//   func (r MyRunner) Main() int {
//     // This will be invoked as a real subprocess of the code under test.
//     // os.Args is set to the args that the real subprocess would have gotten.
//     os.Stderr.WriteString(r.Parameter)
//     return 0
//   }
//
//   // this registers MyRunner as a Runner implementation.
//   var _ = execmock.RegisterRunner(MyRunner{})
//
//   func TestMain(m *testing.M) {
//     // The Intercept function will look for a special environment variable
//     // and run the selected Runner implementation.
//     execmock.Intercept()
//     os.Exit(m.Run())
//   }
//
// And then inside your test:
//
//   ctx := execmock.Init(context.Background())
//   execmock.NewEntry(MyRunner{"hello"}).WithArgs("^", "coolprog").Add(ctx)
//
//   // At this point all commands whose argv[0] is "coolprog" will be mocked
//   // with a MyRunner that prints "hello" to stderr.
//
//   output, err := exec.CommandContext(ctx, "coolprog", "arg").CombinedOutput()
//   So(output, ShouldResemble, []byte("hello"))
//
// If you want to check tha all commands were mocked, and that all mocks were
// used up, you can use ResetState.
//
//   unused, missed := execmock.ResetState(ctx)
package exec

