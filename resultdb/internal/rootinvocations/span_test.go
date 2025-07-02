// Copyright 2025 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package rootinvocations

import (
	"context"
	"fmt"
	"testing"

	"cloud.google.com/go/spanner"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

func TestWriteRootInvocation(t *testing.T) {
	ftt.Run("WriteRootInvocation", t, func(t *ftt.Test) {
		ctx := testutil.SpannerTestContext(t)
		userProvidedID := "test-root-inv"
		requestID := "test-request-id"
		creator := "user:test@example.com"
		now := testclock.TestRecentTimeUTC
		ctx, _ = testclock.UseTime(ctx, now)

		properties := &structpb.Struct{
			Fields: map[string]*structpb.Value{
				"key": structpb.NewStringValue("value"),
			},
		}
		sources := &pb.Sources{
			GitilesCommit: &pb.GitilesCommit{
				Host:       "chromium.googlesource.com",
				Project:    "chromium/src",
				Ref:        "refs/heads/main",
				CommitHash: "1234567890abcdef1234567890abcdef12345678",
				Position:   123,
			},
		}

		inv := &pb.RootInvocation{
			Realm:            "testproject:testrealm",
			Tags:             pbutil.StringPairs("k2", "v2", "k1", "v1"), // Unsorted
			Properties:       properties,
			Sources:          sources,
			SourcesFinal:     true,
			BaselineId:       "try:linux-rel",
			ProducerResource: "//builds.example.com/builds/123",
		}

		opts := WriteOptions{
			ExpectedResultsExpiration: 30 * day,
		}

		_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			WriteRootInvocation(ctx, userProvidedID, requestID, creator, inv, opts)
			return nil
		})
		assert.Loosely(t, err, should.BeNil)

		// Validation
		ctx, cancel := span.ReadOnlyTransaction(ctx)
		defer cancel()

		// Validate RootInvocations table entry.
		readRootInv, err := Read(ctx, invocations.ID(userProvidedID))
		assert.Loosely(t, err, should.BeNil)

		expectedRootInv := proto.Clone(inv).(*pb.RootInvocation)
		expectedRootInv.Name = "rootInvocations/" + userProvidedID
		expectedRootInv.RootInvocationId = userProvidedID
		expectedRootInv.State = pb.RootInvocation_ACTIVE
		expectedRootInv.Creator = creator
		expectedRootInv.Deadline = pbutil.MustTimestampProto(now.Add(defaultInvocationDeadlineDuration))
		pbutil.SortStringPairs(expectedRootInv.Tags)
		// can't verify the spanner commit timestamp
		expectedRootInv.CreateTime = nil
		assert.Loosely(t, readRootInv.CreateTime, should.NotBeNil)
		readRootInv.CreateTime = nil

		assert.That(t, readRootInv, should.Match(expectedRootInv))
		// Validate fields not return by read.
		var uninterestingExpiration spanner.NullTime
		var submitted spanner.NullBool
		var createRequestID string
		var shardID int64
		err = ReadColumns(ctx, invocations.ID(userProvidedID), map[string]any{
			"UninterestingTestVerdictsExpirationTime": &uninterestingExpiration,
			"Submitted":       &submitted,
			"CreateRequestId": &createRequestID,
			"ShardId":         &shardID,
		})
		assert.Loosely(t, err, should.BeNil)
		assert.Loosely(t, uninterestingExpiration.Time, should.Match(now.Add(opts.ExpectedResultsExpiration)))
		assert.Loosely(t, submitted.Bool, should.BeFalse)
		assert.Loosely(t, createRequestID, should.Equal(requestID))
		assert.Loosely(t, shardID, should.BeLessThan(shardIdRange))

		// Validate Invocations table entry.
		legacyInvID := invocations.ID(fmt.Sprintf("root:%s", userProvidedID))
		readLegacyInv, err := invocations.Read(ctx, legacyInvID, invocations.AllFields)
		assert.Loosely(t, err, should.BeNil)

		expectedLegacyInv := &pb.Invocation{
			Name:             legacyInvID.Name(),
			State:            pb.Invocation_ACTIVE,
			Realm:            inv.Realm,
			Deadline:         pbutil.MustTimestampProto(now.Add(defaultInvocationDeadlineDuration)),
			CreatedBy:        creator,
			Tags:             expectedRootInv.Tags,
			ProducerResource: inv.ProducerResource,
			Properties:       inv.Properties,
			IsExportRoot:     true,
			BaselineId:       inv.BaselineId,
			SourceSpec: &pb.SourceSpec{
				Sources: inv.Sources,
				Inherit: false,
			},
			IsSourceSpecFinal:      inv.SourcesFinal,
			TestResultVariantUnion: &pb.Variant{},
		}

		// Can't compare spanner commit timestamp.
		assert.Loosely(t, readLegacyInv.CreateTime, should.NotBeNil)
		readLegacyInv.CreateTime = nil
		expectedLegacyInv.CreateTime = nil

		assert.That(t, readLegacyInv, should.Match(expectedLegacyInv))
		var legacyCreateRequestID spanner.NullString
		var invocationType int64
		var expectedTestResultsExpirationTime spanner.NullTime
		// Also validate fields not returned by invocations.Read().
		err = invocations.ReadColumns(ctx, legacyInvID, map[string]any{
			"Type":                              &invocationType,
			"CreateRequestId":                   &legacyCreateRequestID,
			"ExpectedTestResultsExpirationTime": &expectedTestResultsExpirationTime,
		})
		assert.Loosely(t, err, should.BeNil)
		assert.Loosely(t, legacyCreateRequestID.StringVal, should.Equal(requestID))
		assert.Loosely(t, invocationType, should.Equal(int64(invocations.Root)))
		assert.Loosely(t, expectedTestResultsExpirationTime.Time, should.Match(now.Add(opts.ExpectedResultsExpiration)))

		// Validate RootInvocationShards table entries.
		for i := 0; i < numShards; i++ {
			shardID := computeRootInvocationShardID(userProvidedID, i)
			var shardIndex int64
			var rootInvID invocations.ID
			err := spanutil.ReadRow(ctx, "RootInvocationShards", spanner.Key{shardID}, map[string]any{
				"ShardIndex":       &shardIndex,
				"RootInvocationId": &rootInvID,
			})
			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, shardIndex, should.Equal(i))
			assert.That(t, rootInvID, should.Equal(invocations.ID(userProvidedID)))
		}
	})
}

func TestComputeRootInvocationShardID(t *testing.T) {
	ftt.Run("ComputeRootInvocationShardID", t, func(t *ftt.Test) {
		t.Run(`Works`, func(t *ftt.Test) {
			assert.That(t, computeRootInvocationShardID("abc", 0), should.Equal("0a7816bf:abc"))
			assert.That(t, computeRootInvocationShardID("abc", 1), should.Equal("1a7816bf:abc"))
			assert.That(t, computeRootInvocationShardID("abc", 2), should.Equal("2a7816bf:abc"))
			assert.That(t, computeRootInvocationShardID("abc", 3), should.Equal("3a7816bf:abc"))
			assert.That(t, computeRootInvocationShardID("abc", 10), should.Equal("aa7816bf:abc"))
			assert.That(t, computeRootInvocationShardID("abc", 11), should.Equal("ba7816bf:abc"))
			assert.That(t, computeRootInvocationShardID("abc", 15), should.Equal("fa7816bf:abc"))

		})
	})
}
