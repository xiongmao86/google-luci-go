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

// Package should contains comparisons such as should.Equal to be used with the
// "go.chromium.org/luci/common/testing/truth" library.
//
// Example:
//
//	import (
//	  "testing"
//	  "go.chromium.org/luci/common/testing/truth/assert"
//	  "go.chromium.org/luci/common/testing/truth/should"
//	)
//
//	func TestSomething(t *testing.T) {
//	    assert.That(t, something(), should.Equal("hello"))
//	}
//
// Implementation note: Some functions such as BeBlank are written in this
// package like:
//
//	var BeBlank comparison.Func[string] = func(actual string) ...
//
// This is done to ensure that the following works:
//
//	assert.That(t, something(), should.BeBlank.WithLineContext())
//
// Otherwise, if it was just directly set as `func BeBlank ...`, it would be
// compatible-with comparison.Func[T], but it would not BE
// a `comparison.Func[T]`.
package should
