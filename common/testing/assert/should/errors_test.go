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

package should_test

import (
	"errors"
	"fmt"
	"os"

	. "go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/should"
)

func ExampleErrLike_nil() {
	tb, closer := fakeTestingTB()
	defer closer()

	// Passing
	Check(tb, nil, should.ErrLike(nil))

	// Failing
	Check(tb, errors.New("bad"), should.ErrLike(nil))

	// Output:
	// Check #1 PASS
	// Check #2 should.ErrLike[nil] FAILED
	//   Because: Error was non-nil
	//   Actual: &errors.errorString{s:"bad"}
}

func ExampleErrLike_substring() {
	tb, closer := fakeTestingTB()
	defer closer()

	// Passing
	err := errors.New("my spoon is too big")
	Check(tb, err, should.ErrLike("spoon"))

	// Failing
	Check(tb, err, should.ErrLike("i am a banana."))

	// Output:
	// Check #1 PASS
	// Check #2 should.ErrLike[string] FAILED
	//   Because: `actual.Error()` is missing substring.
	//   Diff (substring not in actual.Error()): "i am a banana." not in "my spoon is too big"
}

func ExampleErrLike_errorsIs() {
	tb, closer := fakeTestingTB()
	defer closer()

	// Passing
	err := errors.New("my spoon is too big")
	Check(tb, fmt.Errorf("etc: %w", err), should.ErrLike(err))

	// Failing
	Check(tb, os.ErrNoDeadline, should.ErrLike(err))

	// Output:
	// Check #1 PASS
	// Check #2 should.ErrLike[error] FAILED
	//   Because: Actual does not contain the expected error.
	//   Diff (-actual, +expected):
	//   |   (*errors.errorString)(
	//   | - 	e"file type does not support deadline",
	//   | + 	e"my spoon is too big",
	//   |   )
}

func ExampleErrLike_badType() {
	tb, closer := fakeTestingTB()
	defer closer()

	// Failing
	defer func() {
		tb.Log("PANIC:", recover())
	}()
	Check(tb, errors.New("neat"), should.ErrLike(11))

	// Output:
	// PANIC: should.ErrLike: got `int`, not `nil`, `string`, or `error`
}
