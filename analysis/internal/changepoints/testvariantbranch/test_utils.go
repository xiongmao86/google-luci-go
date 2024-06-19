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

package testvariantbranch

import (
	"context"

	"cloud.google.com/go/spanner"

	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/analysis/internal/changepoints/inputbuffer"
	"go.chromium.org/luci/analysis/internal/testutil"
)

// SetForTesting replaces the set of stored test variant branches to match the given set.
func SetForTesting(ctx context.Context, tvbs []*Entry) error {
	testutil.MustApply(ctx,
		spanner.Delete("TestVariantBranch", spanner.AllKeys()))
	// Insert the test variant branches.
	_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
		for _, tvb := range tvbs {
			// Copy the entry to avoid modifying the caller's copy.
			tvbCopy := *tvb
			tvbCopy.IsNew = true

			var hs inputbuffer.HistorySerializer
			m, err := tvbCopy.ToMutation(&hs)
			if err != nil {
				return err
			}
			span.BufferWrite(ctx, m)
		}
		return nil
	})
	return err
}
