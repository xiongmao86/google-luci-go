// package convey is a VERY light "BDD-ish" testing library designed to be as
// compatible as possible with `github.com/smartystreets/goconvey/convey` while
// fixing some notable issues:
//
//   - Required, explicit, testing context (No more dependency on
//     https://github.com/jtolio/gls which uses spooky magicks :))
//   - Uses testing.T.Run to be compatible with `go test -run <regex>`.
//   - Convey suites now run in parallel by default.
//   - Explicit compatibility goal with `go test`; mixing and matching
//     convey-based and non-convey-based tests in the same test program is fine
//     because this library only colors inside the lines.
//
// This is, however, missing functionality that the original convey package has:
//   - No assertions show up in the `goconvey` UI. At some point we should build
//     a new Web/Terminal UI, but it should ingest the standard test2json output
//     from `go test -json`, not rely on a custom format.
//     Also see https://github.com/golang/go/issues/43936 which could be a way
//     to output assertion metadata sanely.
//   - Assertions are no longer 'built in'; instead tests directly import
//     `github.com/smarty/assertions/should`.
//
// # BDD-ish?
//
// Specifically, tests and subtests are intended to have "readable" names:
//
//	Convey MyThing
//	  Convey works with X
//	    Convey when blah blah
//
// This library is intentionally doesn't get fancy with BDD verbs in order to
// keep things simple. If you want to alias Convey to other things, then you can
// do so in your own test (e.g. `With`, `As`, `Then`, etc. etc.).
//
// # Terminology
//
//   - 'Convey' - This opens a new suite. The top-most suite defines the point
//     from which all contained suites start their execution.
//   - 'Now' - This suite executes right away; the code calling e.g. ConveyNow
//     will not resume until the suite executes to completion.
//   - 'Each' - This consumes a list of inputs.
//   - 'Map' - This consumes a map of inputs.
//
// The two verbs in this library are chosen somewhat pragmatically; `Convey` as
// a generic term for 'communicating' the next bit. This will run the specified
// test in parallel with other tests in the same program. The other term used is
// `ConveyNow`, and indicates that this test will run immediately, blocking the
// caller of the ConveyNow until it completes.
//
// Under the hood these imply `testing.TB.Parallel()` or not, and all of their
// semantics and caveats apply.
//
// This is not nearly as cute as some BDD frameworks like Cucumber, but that's
// fine :).
//
// # Summary
//
// This package is briefly summarized as:
//
//	import (
//	  "context"
//
//	  "github.com/smarty/assertions/should"
//
//	  "go.chromium.org/luci/common/testing/bdd"
//	)
//
//	func MyThing(s string) string { return s+"thing" }
//
//	func TestMyThing(t *testing.T) {
//	  t.Parallel()  // run TestMyThing in parallel with t.Parallel tests.
//
//	  bdd.Convey(`works`, t, func(t *bdd.Test) {
//	     // note that `*Test` embeds testing.T, with Convey, ConveyNow and So.
//	     t.Log("I'm in the root")                                                     // 1
//
//	     t.Convey(`with context.Background`, func(t *Test) {
//	       // So makes an assertion that the left hand side `should.Equal` the
//	       // right hand side.
//	       t.So(MyThing(context.Background(), "hello"), should.Equal, "hellothing")   // 2
//	     })
//
//	     ctx, closer := SetupImportantContext(context.Background)                     // 3
//	     defer closer()                                                               // 4
//
//	     t.Convey(`with real context`, func(t *Test) {
//	       t.So(MyThing(ctx, "hello"), should.Equal, "hellothing")                    // 5
//
//	       t.Convey(`that has stuff in it`, func(t *Test) {
//	          ctx = context.WithValue(ctx, "key", 100)
//	          t.So(MyThing(ctx, "hello"), should.Equal, "hellothing")                 // 6
//	       })
//	     })
//	  })
//	}
//
// This test generates the following tests, which all run with `t.Parallel()`:
//   - TestMyThing
//   - TestMyThing/works/with_context.Background
//   - TestMyThing/works/with_real_context
//   - TestMyThing/works/with_real_context/that_has_stuff_in_it
//
// The bdd library is not doing anything magical here; The subtests will only
// spawn when the `t.Convey` clause is encountered for the first time with
// a unique name. If your setup code (e.g. statement 1) takes 1 minute, then the
// suites below that will not start for +1 minute.
//
// These tests behave a bit differently than typical t.Run invocations; each of
// them is fully independent and they all execute starting from the top of the
// callback passed to TestRoot.
//
// So for example, the `TestMyThing` test:
//   - does t.Run for the `TestMyThing/works` test
//   - implicitly waits for this to complete.
//
// `TestMyThing/works` will do:
//   - executes statement 1
//   - does t.Run (in parallel) for `TestMyThing/works/with_context.Background`
//   - executes statement 3
//   - does t.Run (in parallel) for `TestMyThing/works/with_real_context`
//   - defer statement 4 executes
//   - implicitly waits for `.../with_context.Background` and
//     `.../with_real_context`.
//
// `TestMyThing/works/with_real_context` will do:
//   - executes statement 1
//   - `works_with_context.Background` is no-op because this test is looking for
//     `with_real_context`.
//   - executes statement 3
//   - executes the callback for `works with real context`
//   - executes statement 5
//   - does t.Run for `TestMyThing/works with real context/with stuff in it`;
//     Convey means that this test will run in parallel.
//   - defer statement 4 executes
//   - implicitly waits for `with stuff in it`
//
// And `TestMyThing/works with real context` will do:
//   - executes statement 1
//   - `works with context.Background` is no-op (no t.Run, no execution of the
//     callback)
//   - executes statement 3
//   - executes the callback for `works with real context`
//   - executes statement 5
//   - executes the callback for `with stuff in it`
//   - executes statement 6
//   - defer statement 4 executes
//
// By writing tests this way, it allows you to manage 'setup' and 'teardown' for
// each individual test case in a very natural way, using standard Go stuff like
// `defer`.
package convey
