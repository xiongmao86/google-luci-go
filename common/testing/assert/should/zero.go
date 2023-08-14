package should

import (
	"go.chromium.org/luci/common/testing/assert/comparisons"
	"go.chromium.org/luci/common/testing/assert/results"
)

func BeZero[T ~int | ~int32 | ~int64 | ~float32 | ~float64]() comparisons.Comparison[T] {
	var wanted T
	return func(actual T) *results.Result {
		return Equal(wanted)(actual)
	}
}
