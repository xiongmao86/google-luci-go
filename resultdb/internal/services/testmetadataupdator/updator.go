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

package testmetadataupdator

import (
	"context"
	"math"
	"strings"
	"time"

	"cloud.google.com/go/spanner"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/proto/mask"
	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/internal/testmetadata"
	"go.chromium.org/luci/resultdb/internal/testresults"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/auth/realms"
	"go.chromium.org/luci/server/span"
	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
)

// Expiration time of a test metadata.
// After expiry, the test metadata will be updated with test metadata in any newer test results.
var metadataExpiry = 48 * time.Hour

// testMetadataUpdator updates TestMetadata rows with test results in a set of invocations.
type testMetadataUpdator struct {
	sources *pb.Sources
	invIDs  invocations.IDSet
}

func newUpdator(sources *pb.Sources, invIDs invocations.IDSet) *testMetadataUpdator {
	return &testMetadataUpdator{sources: sources, invIDs: invIDs}
}

func (u *testMetadataUpdator) run(ctx context.Context) error {
	for invID := range u.invIDs {
		testResults, err := u.queryDeduplicatedTestResults(ctx, invID)
		if err != nil {
			return errors.Annotate(err, "query deduplicated test results, invocation %s", invID).Err()
		}
		var realm string
		if err := invocations.ReadColumns(span.Single(ctx), invID, map[string]any{"Realm": &realm}); err != nil {
			return errors.Annotate(err, "read realm, invocation %s", invID).Err()
		}
		if err := u.createOrUpdataTestMetadata(ctx, realm, testResults); err != nil {
			return errors.Annotate(err, "create or update test metadata, invocation %s", invID).Err()
		}
	}
	return nil
}

func (u *testMetadataUpdator) sourceRef() *pb.SourceRef {
	return &pb.SourceRef{
		System: pb.SourceRef_GIT, // Hardcode the system as only GIT is used at this moment.
		Git: &pb.GitReference{
			Host:    u.sources.GitilesCommit.Host,
			Project: u.sources.GitilesCommit.Project,
			Ref:     u.sources.GitilesCommit.Ref,
		},
	}
}

// queryDeduplicatedTestResults visit all test results in the given invocations.
// and returns the test result with the most test metadata information for each test.
func (u *testMetadataUpdator) queryDeduplicatedTestResults(ctx context.Context, invID invocations.ID) (map[string]*pb.TestResult, error) {
	ctx, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	q := testresults.Query{
		InvocationIDs: invocations.NewIDSet(invID),
		Mask: mask.MustFromReadMask(&pb.TestResult{},
			"test_id",
			"test_metadata",
		),
	}
	deduplicatedTestResults := make(map[string]*pb.TestResult)
	err := q.Run(ctx, func(tr *pb.TestResult) error {
		existing, ok := deduplicatedTestResults[tr.TestId]
		if !ok {
			deduplicatedTestResults[tr.TestId] = tr
			return nil
		}
		if fieldExistenceBitField(existing.TestMetadata) < fieldExistenceBitField(tr.TestMetadata) {
			deduplicatedTestResults[tr.TestId] = tr
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return deduplicatedTestResults, nil
}

// Test metadata rows are updated with test results based one the following rules.
// 1. If test result from a lower commit position than existing test metadata, then no update
// 2. If test result from the same commit position as existing test metadata,
// then only update when more metadata fields were found in the test results.
// 3. If test result from a higher commit position as existing test metadata,
// then update when more or equal number of metadata fields were found in the test results
// OR existing test metadata expired.
func (u *testMetadataUpdator) createOrUpdataTestMetadata(ctx context.Context, realm string, testResults map[string]*pb.TestResult) error {
	testIDs := make([]string, 0, len(testResults))
	for k := range testResults {
		testIDs = append(testIDs, k)
	}
	project, subRealm := realms.Split(realm)
	now := time.Now()
	f := func(ctx context.Context) error {
		seen := make(map[string]bool)
		ms := []*spanner.Mutation{}
		q := testmetadata.Query{
			Project:   project,
			TestIDs:   testIDs,
			SourceRef: u.sourceRef(),
			SubRealm:  subRealm,
		}
		err := q.Run(ctx, func(tmd *testmetadata.TestMetadataRow) error {
			seen[tmd.TestID] = true
			if u.sources.GitilesCommit.Position < tmd.Position {
				return nil
			}
			newMetadata := testResults[tmd.TestID].TestMetadata
			newBitField := fieldExistenceBitField(newMetadata)
			existingBitField := fieldExistenceBitField(tmd.TestMetadata)
			if (u.sources.GitilesCommit.Position == tmd.Position && newBitField > existingBitField) ||
				(u.sources.GitilesCommit.Position > tmd.Position &&
					(tmd.LastUpdated.Add(metadataExpiry).Before(now) || newBitField >= existingBitField)) {
				mutation, err := u.testMetadataMutation(project, subRealm, testResults[tmd.TestID])
				if err != nil {
					return err
				}
				ms = append(ms, mutation)
			}
			return nil
		})
		if err != nil {
			return err
		}
		for testID := range testResults {
			if !seen[testID] {
				mutation, err := u.testMetadataMutation(project, subRealm, testResults[testID])
				if err != nil {
					return err
				}
				ms = append(ms, mutation)
			}
		}
		span.BufferWrite(ctx, ms...)
		return nil
	}
	_, err := span.ReadWriteTransaction(ctx, f)
	if err != nil {
		return err
	}
	return nil
}

func (u *testMetadataUpdator) testMetadataMutation(project, subRealm string, tr *pb.TestResult) (*spanner.Mutation, error) {
	refHash, err := pbutil.RefHash(u.sourceRef())
	if err != nil {
		return nil, err
	}
	row := map[string]any{
		"Project":     project,
		"TestId":      tr.TestId,
		"RefHash":     refHash,
		"SubRealm":    subRealm,
		"LastUpdated": spanner.CommitTimestamp,
		"SourceRef":   spanutil.Compressed(pbutil.MustMarshal(u.sourceRef())),
		"Position":    int64(u.sources.GitilesCommit.Position),
	}
	if tr.TestMetadata != nil {
		row["TestMetadata"] = spanutil.Compressed(pbutil.MustMarshal(tr.TestMetadata))
	}
	mutation := spanner.InsertOrUpdateMap("TestMetadata", spanutil.ToSpannerMap(row))
	return mutation, nil
}

// fieldExistenceBitField returns bit fields contains 0 or 1 in each bit to indicate
// the existence of each field in the test metadata.
// Fields from the lowest bit to highest bit:
// TestMetadata.name
// TestMetadata.location.repo
// TestMetadata.location.file_name
// TestMetadata.location.line
// TestMetadata.bug_component
func fieldExistenceBitField(metadata *pb.TestMetadata) uint8 {
	bitField := uint8(0)
	bitFieldOrder := []string{
		"name",
		"location.repo",
		"location.file_name",
		"location.line",
		"bug_component",
	}
	for i, k := range bitFieldOrder {
		if exist(strings.Split(k, "."), metadata.ProtoReflect()) {
			bitField += uint8(math.Pow(2, float64(i)))
		}
	}
	return bitField
}

func exist(fieldNameTokens []string, message protoreflect.Message) bool {
	if len(fieldNameTokens) == 0 {
		return true
	}
	curName := fieldNameTokens[0]
	fd := message.Descriptor().Fields().ByTextName(curName)
	if message.Has(fd) {
		if fd.Kind() == protoreflect.MessageKind {
			return exist(fieldNameTokens[1:], message.Get(fd).Message())
		}
		return len(fieldNameTokens) == 1
	}
	return false
}
