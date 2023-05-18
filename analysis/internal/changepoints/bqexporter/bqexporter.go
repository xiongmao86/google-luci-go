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

// Package bqexporter handles the export of test variant analysis results
// to BigQuery.
package bqexporter

import (
	"context"
	"encoding/hex"

	"go.chromium.org/luci/analysis/internal/changepoints/inputbuffer"
	tvbr "go.chromium.org/luci/analysis/internal/changepoints/testvariantbranch"
	bqpb "go.chromium.org/luci/analysis/proto/bq"
)

// RowInput represents the data for a TestVariantBranchRow.
// It consists of TestVariantBranch and segments of the input buffer.
// In theory, we may be run the changepoint analysis again for the
// input buffer to get the segments, but it may be expensive, so we
// made a decision to reuse the input segments from the existing analysis.
type RowInput struct {
	TestVariantBranch *tvbr.TestVariantBranch
	// Segments are sorted by commit position (lowest first).
	InputBufferSegments []*inputbuffer.Segment
}

// ExportTestVariantBranch export test variant branch to BigQuery.
func ExportTestVariantBranch(ctx context.Context, tvb *tvbr.TestVariantBranch) error {
	// TODO (nqmtuan): Implement this.
	return nil
}

func ToBigQueryRow(ri *RowInput) *bqpb.TestVariantBranchRow {
	tvb := ri.TestVariantBranch
	row := &bqpb.TestVariantBranchRow{
		Project:     tvb.Project,
		TestId:      tvb.TestID,
		VariantHash: tvb.VariantHash,
		RefHash:     hex.EncodeToString(tvb.RefHash),
		// Variant: ,
	}
	return row
}
