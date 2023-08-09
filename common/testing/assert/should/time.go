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
	"fmt"
	"time"

	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/result"
)

func HappenBefore(target time.Time) assert.Comparison[time.Time] {
	return func(actual time.Time) *result.Failure {
		if actual.Before(target) {
			return nil
		}

		return &result.Failure{
			Comparison: "should.HappenBefore",
			Expected:   target,
		}
	}
}

func HappenOnOrBefore(target time.Time) assert.Comparison[time.Time] {
	return func(actual time.Time) *result.Failure {
		if actual.Equal(target) || actual.Before(target) {
			return nil
		}

		return &result.Failure{
			Comparison: "should.HappenOnOrBefore",
			Expected:   target,
		}
	}
}

func HappenAfter(target time.Time) assert.Comparison[time.Time] {
	return func(actual time.Time) *result.Failure {
		if actual.After(target) {
			return nil
		}

		return &result.Failure{
			Comparison: "should.HappenAfter",
			Expected:   target,
		}
	}
}

func HappenOnOrAfter(target time.Time) assert.Comparison[time.Time] {
	return func(actual time.Time) *result.Failure {
		if actual.Equal(target) || actual.After(target) {
			return nil
		}

		return &result.Failure{
			Comparison: "should.HappenOnOrAfter",
			Expected:   target,
		}
	}
}

func HappenOnOrBetween(lower, upper time.Time) assert.Comparison[time.Time] {
	if !lower.Before(upper) {
		panic("should.HappenOnOrBetween: !lower.Before(upper)")
	}

	return func(actual time.Time) *result.Failure {
		if actual.Equal(lower) || actual.Equal(upper) {
			return nil
		}
		if actual.After(lower) && actual.Before(upper) {
			return nil
		}

		return &result.Failure{
			Comparison: "should.HappenOnOrBetween",
			Expected:   fmt.Sprintf("[%v, %v]", lower, upper),
		}
	}
}

func HappenWithin(target time.Time, delta time.Duration) assert.Comparison[time.Time] {
	if delta < 0 {
		panic("should.HappenAlmostAt: negative delta")
	}

	lower := target.Add(-delta)
	upper := target.Add(delta)

	return func(actual time.Time) *result.Failure {
		if actual.Equal(lower) || actual.Equal(upper) {
			return nil
		}
		if actual.After(lower) && actual.Before(upper) {
			return nil
		}

		return &result.Failure{
			Comparison: "should.HappenAlmostAt",
			Expected:   fmt.Sprintf("[%v, %v]", lower, upper),
		}
	}
}
