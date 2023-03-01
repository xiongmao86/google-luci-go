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

// Package changepoints handles change point detection and analysis.
// See go/luci-test-variant-analysis-design for details.
package changepoints

import (
	"context"

	"cloud.google.com/go/spanner"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/span"
	"google.golang.org/grpc/codes"

	ispan "go.chromium.org/luci/analysis/internal/span"
)

// hasCheckPoint returns true if a checkpoint exists in the
// TestVariantBranchCheckpoint table.
func hasCheckPoint(ctx context.Context, cp *CheckPoint) (bool, error) {
	txn := span.Single(ctx)
	_, err := span.ReadRow(txn, "TestVariantBranchCheckpoint", spanner.Key{cp.InvID, cp.StartingTestID, cp.StartingVariantHash}, []string{"InvocationId"})
	if err != nil {
		if spanner.ErrCode(err) == codes.NotFound {
			return false, nil
		}
		return false, errors.Annotate(err, "read TestVariantBranchCheckpoint").Err()
	}
	// No error, row exists.
	return true, nil
}

// ToMutation return a spanner Mutation to insert a CheckPoint into
func (cp *CheckPoint) ToMutation() *spanner.Mutation {
	values := map[string]any{
		"InvocationId":        cp.InvID,
		"StartingTestId":      cp.StartingTestID,
		"StartingVariantHash": cp.StartingVariantHash,
		"InsertionTime":       spanner.CommitTimestamp,
	}
	return ispan.InsertMap("TestVariantBranchCheckpoint", values)
}
