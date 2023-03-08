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

package changepoints

import (
	"context"

	"cloud.google.com/go/spanner"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/span"
	"google.golang.org/grpc/codes"

	spanutil "go.chromium.org/luci/analysis/internal/span"
	pb "go.chromium.org/luci/analysis/proto/v1"
)

// TestVariantBranch represents one row in the TestVariantBranch spanner table.
// See go/luci-test-variant-analysis-design for details.
type TestVariantBranch struct {
	// IsNew is a boolean to denote if the TestVariantBranch is new or already
	// existed in Spanner.
	// It is used for reducing the number of mutations. For example, the Variant
	// field is only inserted once.
	IsNew                  bool
	Project                string
	TestID                 string
	VariantHash            string
	GitVariantHash         string
	Variant                *pb.Variant
	InputBuffer            *InputBuffer
	RecentChangepointCount int64
	// TODO (nqmtuan): Add output buffer.
}

// FetchTestVariantBranch fetches a row from TestVariantBranch spanner table
// from the primary keys, and returns the object fetched.
// If not found, then set the bool to false.
// This function assumes that it is running inside a transaction.
func FetchTestVariantBranch(ctx context.Context, project string, testID string, variantHash string, gitVariantHash string) (*TestVariantBranch, bool, error) {
	// Fetches from spanner
	cols := []string{"Variant", "HotInputBuffer", "ColdInputBuffer", "RecentChangepointCount"}
	row, err := span.ReadRow(ctx, "TestVariantBranch", spanner.Key{project, testID, variantHash, gitVariantHash}, cols)

	if err != nil {
		if spanner.ErrCode(err) == codes.NotFound {
			return nil, false, nil
		}
		return nil, false, errors.Annotate(err, "read TestVariantBranch").Err()
	}

	tvb := &TestVariantBranch{
		IsNew:          false,
		Project:        project,
		TestID:         testID,
		VariantHash:    variantHash,
		GitVariantHash: gitVariantHash,
	}

	var b spanutil.Buffer
	var hotBuffer []byte
	var coldBuffer []byte
	var recentChangepointCount int64
	if err := b.FromSpanner(row, &tvb.Variant, &hotBuffer, &coldBuffer, &recentChangepointCount); err != nil {
		return nil, true, errors.Annotate(err, "read values from spanner").Err()
	}

	tvb.RecentChangepointCount = recentChangepointCount
	tvb.InputBuffer = &InputBuffer{
		HotBufferCapacity:  defaultHotBufferCapacity,
		ColdBufferCapacity: defaultColdBufferCapacity,
	}

	tvb.InputBuffer.HotBuffer, err = DecodeHistory(hotBuffer)
	if err != nil {
		return nil, true, errors.Annotate(err, "Decode hot history").Err()
	}
	tvb.InputBuffer.ColdBuffer, err = DecodeHistory(coldBuffer)
	if err != nil {
		return nil, true, errors.Annotate(err, "Decode cold history").Err()
	}

	return tvb, true, nil
}

// ToMutation returns a spanner Mutation to insert a TestVariantBranch to
// Spanner table.
func (tvb *TestVariantBranch) ToMutation() *spanner.Mutation {
	values := map[string]any{
		"Project":          tvb.Project,
		"TestId":           tvb.TestID,
		"VariantHash":      tvb.VariantHash,
		"GitReferenceHash": tvb.GitVariantHash,
		"LastUpdated":      spanner.CommitTimestamp,
	}

	// Variant needs to be updated only once.
	if tvb.IsNew {
		values["Variant"] = spanutil.ToSpanner(tvb.Variant)
		// FinalizingSegment and FinalizedSegments are NOT NULL.
		values["FinalizingSegment"] = []byte{}
		values["FinalizedSegments"] = []byte{}
	}

	// Based on the flow, we should always update the hot buffer.
	values["HotInputBuffer"] = EncodeHistory(tvb.InputBuffer.HotBuffer)

	// We should only update the cold buffer if it is dirty
	if tvb.InputBuffer.IsColdBufferDirty {
		values["ColdInputBuffer"] = EncodeHistory(tvb.InputBuffer.ColdBuffer)
	}

	values["RecentChangepointCount"] = tvb.RecentChangepointCount

	// TODO (nqmtuan): Handle the mutation for output buffer.
	return spanutil.InsertMap("TestVariantBranch", values)
}
