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

// Package variantrecords provides APIs to store/query unique variants for each
// test to/from spanner.
package variantrecords

import (
	"context"
	"time"

	"cloud.google.com/go/spanner"

	"go.chromium.org/luci/resultdb/internal/spanutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/span"
)

type testVariantKey struct {
	testID      string
	variantHash string
}

// RecordVariants records all the variants in testResults.
func RecordVariants(ctx context.Context, realm string, testResults []*pb.TestResult) {
	// Find all unique test variants.
	var variantRecords = map[testVariantKey]*pb.Variant{}
	for _, r := range testResults {
		key := testVariantKey{
			testID:      r.TestId,
			variantHash: r.VariantHash,
		}
		variantRecords[key] = r.Variant
	}

	// Record all unique test variants.
	mutations := make([]*spanner.Mutation, 0, len(variantRecords))
	for key, variant := range variantRecords {
		row := map[string]interface{}{
			"Realm":          realm,
			"TestId":         key.testID,
			"VariantHash":    key.variantHash,
			"Variant":        variant,
			"LastRecordTime": spanner.CommitTimestamp,
		}
		mut := spanner.InsertOrUpdateMap("VariantRecords", spanutil.ToSpannerMap(row))
		mutations = append(mutations, mut)
	}

	span.BufferWrite(ctx, mutations...)
}

// GetVariantRecord reterives the variant record (including the vairant
// definition and last record time) with the specified realm, testId, and
// variantHash.
func GetVariantRecord(ctx context.Context, realm string, testID string, variantHash string) (*pb.Variant, *time.Time, error) {
	key := spanner.Key{realm, testID, variantHash}
	var variant *pb.Variant
	var lastRecordTime time.Time
	err := spanutil.ReadRow(ctx, "VariantRecords", key, map[string]interface{}{
		"Variant":        &variant,
		"LastRecordTime": &lastRecordTime,
	})
	if err != nil {
		return nil, nil, err
	}
	return variant, &lastRecordTime, nil
}

// ListVariantRecord reterives the all the variants associated with the
// specified testId, in the specified realm.
func ListVariantRecord(ctx context.Context, req *pb.ListVariantsRequest) (*pb.ListVariantsResponse, error) {
	st := spanner.NewStatement(`
		SELECT Variant, VariantHash
		FROM VariantRecords
		WHERE Realm = @realm AND TestId = @testId AND VariantHash > @pageToken
		ORDER BY VariantHash ASC
		LIMIT @pageSize
	`)
	st.Params = map[string]interface{}{
		"realm":     req.Realm,
		"testId":    req.TestId,
		"pageToken": req.PageToken,
		"pageSize":  int(req.PageSize),
	}

	bundles := make([]*pb.VariantBundle, 0, req.PageSize)

	var b spanutil.Buffer
	err := span.Query(ctx, st).Do(func(r *spanner.Row) error {
		bundle := &pb.VariantBundle{}
		if err := b.FromSpanner(r, &bundle.Variant, &bundle.Hash); err != nil {
			return err
		}

		bundles = append(bundles, bundle)
		return nil
	})
	if err != nil {
		return nil, err
	}

	res := &pb.ListVariantsResponse{
		Variants: bundles,
	}
	if len(bundles) == int(req.PageSize) {
		res.NextPageToken = bundles[req.PageSize-1].Hash
	}

	return res, nil
}
