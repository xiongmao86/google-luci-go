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

package should

import (
	"strings"

	"go.chromium.org/luci/common/testing/assert/assertimpl"
)

func ContainSubstring(substr string) assertimpl.Comparison[string] {
	return func(actual string) *assertimpl.Result {
		if strings.Contains(actual, substr) {
			return nil
		}
		return assertimpl.NewResult("should.ContainSubstring").
			SetDiff(actual, substr).
			SetDiffHintNames("actual", "substring", "")
	}
}

func NotContainSubstring(substr string) assertimpl.Comparison[string] {
	return func(actual string) *assertimpl.Result {
		if !strings.Contains(actual, substr) {
			return nil
		}
		return assertimpl.NewResult("should.NotContainSubstring").
			SetDiff(actual, substr).
			SetDiffHintNames("actual", "substring", "")
	}
}

func HaveSuffix(suffix string) assertimpl.Comparison[string] {
	return func(actual string) *assertimpl.Result {
		if strings.HasSuffix(actual, suffix) {
			return nil
		}
		return assertimpl.NewResult("should.HaveSuffix").
			SetDiff(actual, suffix).
			SetDiffHintNames("actual", "suffix", "")
	}
}

func NotHaveSuffix(suffix string) assertimpl.Comparison[string] {
	return func(actual string) *assertimpl.Result {
		if !strings.HasSuffix(actual, suffix) {
			return nil
		}
		return assertimpl.NewResult("should.NotHaveSuffix").
			SetDiff(actual, suffix).
			SetDiffHintNames("actual", "suffix", "")
	}
}

func HavePrefix(prefix string) assertimpl.Comparison[string] {
	return func(actual string) *assertimpl.Result {
		if strings.HasPrefix(actual, prefix) {
			return nil
		}
		return assertimpl.NewResult("should.HavePrefix").
			SetDiff(actual, prefix).
			SetDiffHintNames("actual", "prefix", "")
	}
}

func NotHavePrefix(prefix string) assertimpl.Comparison[string] {
	return func(actual string) *assertimpl.Result {
		if !strings.HasPrefix(actual, prefix) {
			return nil
		}
		return assertimpl.NewResult("should.NotHavePrefix").
			SetDiff(actual, prefix).
			SetDiffHintNames("actual", "prefix", "")
	}
}
