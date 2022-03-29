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

// Package metrics exports metrics used by the quota library.
package metrics

import (
	"context"

	"go.chromium.org/luci/common/tsmon/metric"
)

var (
	insufficientQuota = metric.NewCounter(
		"luci/quota/insufficient_quota",
		"Number of times ErrInsufficientQuota was returned.",
		nil,
	)

	updateQuota = metric.NewCounter(
		"luci/quota/update_quota",
		"Number of times UpdateQuota was called.",
		nil,
	)
)

// InsufficientQuota reports a single instance of ErrInsufficientQuota.
func InsufficientQuota(ctx context.Context) {
	insufficientQuota.Add(ctx, 1)
}

// UpdateQuota reports a single UpdateQuota call for the given number of
// entries.
func UpdateQuota(ctx context.Context, entries int) {
	updateQuota.Add(ctx, int64(entries))
}
