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

// Package uniquevariants provides APIs to store/query unique variants for each
// test to/from spanner.
package uniquevariants

import (
	"context"
	"time"

	"cloud.google.com/go/spanner"

	"go.chromium.org/luci/resultdb/internal/spanutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/span"
)

// UniqueVariantID is a struct that identifies a UniqueVariant.
type UniqueVariantID struct {
	Realm       string
	TestID      string
	VariantHash string
}

// Key returns a UniqueVariant spanner key.
func (id UniqueVariantID) Key() spanner.Key {
	return spanner.Key{id.Realm, id.TestID, id.VariantHash}
}

// UniqueVariant is a struct that represents a unique variant.
// Each unique variant is identified by its Realm, TestID, and VariantHash.
type UniqueVariant struct {
	Realm          string
	TestID         string
	VariantHash    string
	Variant        *pb.Variant
	LastRecordTime time.Time
}

// FromTestResults computes a list of unique variants from the given
// testResults with LastRecordTime being set to spanner.CommitTimestamp.
func FromTestResults(realm string, testResults []*pb.TestResult) []*UniqueVariant {
	// Find all unique test variants.
	var variantsMap = make(map[UniqueVariantID]*pb.Variant)
	for _, r := range testResults {
		id := UniqueVariantID{
			Realm:       realm,
			TestID:      r.TestId,
			VariantHash: r.VariantHash,
		}
		variantsMap[id] = r.Variant
	}

	// Record all unique test variants.
	ret := make([]*UniqueVariant, 0, len(variantsMap))
	for id, variant := range variantsMap {
		uv := &UniqueVariant{
			Realm:          id.Realm,
			TestID:         id.TestID,
			VariantHash:    id.VariantHash,
			Variant:        variant,
			LastRecordTime: spanner.CommitTimestamp,
		}
		ret = append(ret, uv)
	}

	return ret
}

// InsertOrUpdate inserts the provided unique variants to the spanner or update
// them if they already exist.
func InsertOrUpdate(ctx context.Context, variants ...*UniqueVariant) {
	mutations := make([]*spanner.Mutation, 0, len(variants))
	for _, variant := range variants {
		row := map[string]interface{}{
			"Realm":          variant.Realm,
			"TestId":         variant.TestID,
			"VariantHash":    variant.VariantHash,
			"Variant":        variant.Variant,
			"LastRecordTime": spanner.CommitTimestamp,
		}
		mut := spanner.InsertOrUpdateMap("UniqueVariants", spanutil.ToSpannerMap(row))
		mutations = append(mutations, mut)
	}

	span.BufferWrite(ctx, mutations...)
}

// Read reterives the UniqueVariant for the given id.
func Read(ctx context.Context, id UniqueVariantID) (*UniqueVariant, error) {
	ret := &UniqueVariant{
		Realm:       id.Realm,
		TestID:      id.TestID,
		VariantHash: id.VariantHash,
	}
	err := spanutil.ReadRow(ctx, "UniqueVariants", id.Key(), map[string]interface{}{
		"Variant":        &ret.Variant,
		"LastRecordTime": &ret.LastRecordTime,
	})
	if err != nil {
		return nil, err
	}
	return ret, nil
}

// Query reterives the all the unique variants associated with the specified
// testIi, in the specified realm.
func Query(ctx context.Context, req *pb.QueryVariantsRequest) (*pb.QueryVariantsResponse, error) {
	st := spanner.NewStatement(`
		SELECT Variant, VariantHash
		FROM UniqueVariants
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

	res := &pb.QueryVariantsResponse{
		Variants: bundles,
	}
	if len(bundles) == int(req.PageSize) {
		res.NextPageToken = bundles[req.PageSize-1].Hash
	}

	return res, nil
}
