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

// Package uniquetestvariants provides APIs to store/query unique variants for
// each test to/from spanner.
package uniquetestvariants

import (
	"context"
	"time"

	"cloud.google.com/go/spanner"

	"go.chromium.org/luci/resultdb/internal/spanutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/span"
)

// UniqueTestVariantID is a struct that identifies a UniqueTestVariant.
type UniqueTestVariantID struct {
	Realm       string
	TestID      string
	VariantHash string
}

// Key returns a UniqueTestVariant spanner key.
func (id UniqueTestVariantID) Key() spanner.Key {
	return spanner.Key{id.Realm, id.TestID, id.VariantHash}
}

// UniqueTestVariant is a struct that represents a unique variant.
// Each unique variant is identified by its Realm, TestID, and VariantHash.
type UniqueTestVariant struct {
	UniqueTestVariantID
	Variant        *pb.Variant
	LastRecordTime time.Time
}

// FromTestResults returns the unique test variants that occurred in the given
// testResults in a map, where the key is the `UniqueTestVariantID` and
// the value is the `UniqueTestVariant`.
func FromTestResults(realm string, testResults []*pb.TestResult) map[UniqueTestVariantID]*UniqueTestVariant {
	// Find all unique test variants.
	var ret = make(map[UniqueTestVariantID]*UniqueTestVariant)
	for _, r := range testResults {
		id := UniqueTestVariantID{
			Realm:       realm,
			TestID:      r.TestId,
			VariantHash: r.VariantHash,
		}
		ret[id] = &UniqueTestVariant{
			UniqueTestVariantID: id,
			Variant:             r.Variant,
			LastRecordTime:      time.Time{},
		}
	}

	return ret
}

// IDsFromMap returns the keys in a `map[UniqueTestVariantID]*UniqueTestVariant`.
func IDsFromMap(utvMap map[UniqueTestVariantID]*UniqueTestVariant) []UniqueTestVariantID {
	ret := make([]UniqueTestVariantID, 0, len(utvMap))
	for id := range utvMap {
		ret = append(ret, id)
	}
	return ret
}

// FromMap returns the values in a `map[UniqueTestVariantID]*UniqueTestVariant`.
func FromMap(utvMap map[UniqueTestVariantID]*UniqueTestVariant) []*UniqueTestVariant {
	ret := make([]*UniqueTestVariant, 0, len(utvMap))
	for _, utv := range utvMap {
		ret = append(ret, utv)
	}
	return ret
}

// QueryFromTestResults returns a list of unique variants from spanner that
// occurred in the given testResults.
// If the unique test variant was not recorded, its LastRecordTime is set to
// time.Time{}.
func QueryFromTestResults(ctx context.Context, realm string, testResults []*pb.TestResult) ([]*UniqueTestVariant, error) {
	// Find all unique test variants.
	var variantsMap = make(map[UniqueTestVariantID]*UniqueTestVariant)
	for _, r := range testResults {
		id := UniqueTestVariantID{
			Realm:       realm,
			TestID:      r.TestId,
			VariantHash: r.VariantHash,
		}
		variantsMap[id] = &UniqueTestVariant{
			UniqueTestVariantID: id,
			Variant:             r.Variant,
			LastRecordTime:      time.Time{},
		}
	}

	// Read the LastRecordTime from spanner.
	keys := make([]spanner.Key, 0, len(variantsMap))
	for id := range variantsMap {
		keys = append(keys, id.Key())
	}
	err := span.Read(ctx, "UniqueTestVariants", spanner.KeySetFromKeys(keys...), []string{"TestId", "VariantHash", "LastRecordTime"}).Do(func(r *spanner.Row) error {
		id := UniqueTestVariantID{Realm: realm}
		var lastRecordTime time.Time
		err := r.Columns(&id.TestID, &id.VariantHash, &lastRecordTime)
		if err != nil {
			return err
		}

		variantsMap[id].LastRecordTime = lastRecordTime
		return nil
	})
	if err != nil {
		return nil, err
	}

	return FromMap(variantsMap), nil
}

// FilterRecordedBefore returns a list of unique test variants from the given
// list with LastRecordTime less than beforeTime.
func FilterRecordedBefore(uniqueTestVariants []*UniqueTestVariant, beforeTime time.Time) []*UniqueTestVariant {
	ret := make([]*UniqueTestVariant, 0)
	for _, uv := range uniqueTestVariants {
		if uv.LastRecordTime.Before(beforeTime) {
			ret = append(ret, uv)
		}
	}
	return ret
}

// InsertOrUpdate inserts the provided unique test variants to the spanner or
// update them if they already exist.
func InsertOrUpdate(ctx context.Context, variants ...*UniqueTestVariant) {
	mutations := make([]*spanner.Mutation, 0, len(variants))
	for _, variant := range variants {
		row := map[string]interface{}{
			"Realm":          variant.Realm,
			"TestId":         variant.TestID,
			"VariantHash":    variant.VariantHash,
			"Variant":        variant.Variant,
			"LastRecordTime": spanner.CommitTimestamp,
		}
		mut := spanner.InsertOrUpdateMap("UniqueTestVariants", spanutil.ToSpannerMap(row))
		mutations = append(mutations, mut)
	}

	span.BufferWrite(ctx, mutations...)
}

// Read reterives the UniqueTestVariant for the given id.
func Read(ctx context.Context, id UniqueTestVariantID) (*UniqueTestVariant, error) {
	ret := &UniqueTestVariant{
		UniqueTestVariantID: id,
	}
	err := spanutil.ReadRow(ctx, "UniqueTestVariants", id.Key(), map[string]interface{}{
		"Variant":        &ret.Variant,
		"LastRecordTime": &ret.LastRecordTime,
	})
	if err != nil {
		return nil, err
	}
	return ret, nil
}

// Query reterives the all the unique variants associated with the specified
// testId, in the specified realm.
func Query(ctx context.Context, req *pb.QueryUniqueTestVariantsRequest) (*pb.QueryUniqueTestVariantsResponse, error) {
	st := spanner.NewStatement(`
		SELECT Variant, VariantHash
		FROM UniqueTestVariants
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

	uniqueTestVariants := make([]*pb.UniqueTestVariant, 0, req.PageSize)

	var b spanutil.Buffer
	err := span.Query(ctx, st).Do(func(r *spanner.Row) error {
		utv := &pb.UniqueTestVariant{
			Realm:  req.Realm,
			TestId: req.TestId,
		}
		if err := b.FromSpanner(r, &utv.Variant, &utv.VariantHash); err != nil {
			return err
		}

		uniqueTestVariants = append(uniqueTestVariants, utv)
		return nil
	})
	if err != nil {
		return nil, err
	}

	res := &pb.QueryUniqueTestVariantsResponse{
		Variants: uniqueTestVariants,
	}
	if len(uniqueTestVariants) == int(req.PageSize) {
		res.NextPageToken = uniqueTestVariants[req.PageSize-1].VariantHash
	}

	return res, nil
}
