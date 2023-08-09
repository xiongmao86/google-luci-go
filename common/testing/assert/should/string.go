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

	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/result"
)

func ContainSubstring(substr string) assert.Comparison[string] {
	return func(actual string) *result.Failure {
		if strings.Contains(actual, substr) {
			return nil
		}
		return &result.Failure{
			Comparison: "should.ContainSubstring",
			Expected:   substr,
		}
	}
}

func NotContainSubstring(substr string) assert.Comparison[string] {
	return func(actual string) *result.Failure {
		if !strings.Contains(actual, substr) {
			return nil
		}
		return &result.Failure{
			Comparison: "should.NotContainSubstring",
			Expected:   substr,
		}
	}
}

func HaveSuffix(suffix string) assert.Comparison[string] {
	return func(actual string) *result.Failure {
		if strings.HasSuffix(actual, suffix) {
			return nil
		}
		return &result.Failure{
			Comparison: "should.HaveSuffix",
			Expected:   suffix,
		}
	}
}

func NotHaveSuffix(suffix string) assert.Comparison[string] {
	return func(actual string) *result.Failure {
		if !strings.HasSuffix(actual, suffix) {
			return nil
		}
		return &result.Failure{
			Comparison: "should.NotHaveSuffix",
			Expected:   suffix,
		}
	}
}

func HavePrefix(suffix string) assert.Comparison[string] {
	return func(actual string) *result.Failure {
		if strings.HasPrefix(actual, suffix) {
			return nil
		}
		return &result.Failure{
			Comparison: "should.HavePrefix",
			Expected:   suffix,
		}
	}
}

func NotHavePrefix(suffix string) assert.Comparison[string] {
	return func(actual string) *result.Failure {
		if !strings.HasPrefix(actual, suffix) {
			return nil
		}
		return &result.Failure{
			Comparison: "should.NotHavePrefix",
			Expected:   suffix,
		}
	}
}
