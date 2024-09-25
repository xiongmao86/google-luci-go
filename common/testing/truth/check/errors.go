// Copyright 2024 The LUCI Authors.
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

package check

import (
	"testing"

	"go.chromium.org/luci/common/testing/truth/should"
)

// NoErr is a short helper to check that a given `err` is nil.
//
// This is identical to:
//
//	check.That(t, err, should.ErrLike(nil))
//
// See [should.ErrLike].
func NoErr(t testing.TB, err error) bool {
	if err != nil {
		t.Helper()
		return /*check*/ That(t, err, should.ErrLike(nil))
	}
	return true
}

// ErrIsLike is a short helper to check that a given `err` matches a string or
// error `target`.
//
// This is identical to:
//
//	check.That(t, err, should.ErrLike(target))
//
// See [should.ErrLike].
func ErrIsLike(t testing.TB, err error, target any) bool {
	t.Helper()
	return /*check*/ That(t, err, should.ErrLike(target))
}
