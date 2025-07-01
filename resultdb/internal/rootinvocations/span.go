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

// Package rootinvocations defines functions to interact with spanner.
package rootinvocations

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"time"

	"cloud.google.com/go/spanner"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/rand/mathrand"
	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/span"
)

const (
	// numShards is the fixed number of shards for RootInvocationShards.
	// As per the schema, this is currently 16.
	numShards = 16

	// shardIdRange is the range for the ShardId column in the RootInvocations table
	//  used for preventing hotspots in global secondary indexes.
	shardIdRange = 100

	day = 24 * time.Hour

	// By default, finalize the invocation 2d after creation if it is still
	// incomplete.
	defaultInvocationDeadlineDuration = 2 * day
)

type WriteOptions struct {
	// Duration since invocation creation after which to delete expected test
	// results (uninteresting test verdicts for status v2).
	ExpectedResultsExpiration time.Duration
}

// CreateRootInvocationInTransaction inserts the following into spanner.
//   - a new root invocation record,
//   - the corresponding legacy invocation record
//   - sharding records in RootInvocationShards
//
// MUST called in a spanner write transaction.
func WriteRootInvocation(
	ctx context.Context,
	userProvidedID, requestID, creator string,
	inv *pb.RootInvocation,
	opts WriteOptions,
) {

	now := clock.Now(ctx).UTC()
	fullInv := proto.Clone(inv).(*pb.RootInvocation)
	if fullInv.State == pb.RootInvocation_STATE_UNSPECIFIED {
		fullInv.State = pb.RootInvocation_ACTIVE
	}
	if fullInv.State != pb.RootInvocation_FINALIZING && fullInv.State != pb.RootInvocation_ACTIVE {
		// validateCreateInvocationRequest should have rejected any other states.
		panic("do not create root invocations in states other than active or finalizing")
	}
	fullInv.Creator = creator
	if fullInv.Deadline == nil {
		fullInv.Deadline = pbutil.MustTimestampProto(now.Add(defaultInvocationDeadlineDuration))
	}
	pbutil.NormalizeRootInvocation(fullInv)

	// Create mutation for the RootInvocations table record.
	rootInvMutation := prepareRootInvocationMutation(
		ctx,
		userProvidedID,
		requestID,
		now,
		fullInv,
		opts.ExpectedResultsExpiration,
	)

	// Create mutation for the legacy invocation table record.
	invMutation := prepareLegacyInvocationMutation(
		ctx,
		userProvidedID,
		requestID,
		now,
		fullInv,
		opts.ExpectedResultsExpiration,
	)

	// Create mutation for the RootInvocationShards table records.
	shardMutations := prepareShardMutations(userProvidedID)

	mutations := []*spanner.Mutation{rootInvMutation, invMutation}
	mutations = append(mutations, shardMutations...)
	span.BufferWrite(ctx, mutations...)
}

func prepareRootInvocationMutation(
	ctx context.Context,
	userProvidedID, requestID string,
	now time.Time,
	inv *pb.RootInvocation,
	uninterestingTestVerdictsExpiration time.Duration,
) *spanner.Mutation {

	row := map[string]interface{}{
		"RootInvocationId": invocations.ID(userProvidedID),
		"ShardId":          mathrand.Intn(ctx, shardIdRange),
		"State":            inv.State,
		"Realm":            inv.Realm,
		"CreateTime":       spanner.CommitTimestamp,
		"CreatedBy":        inv.Creator,
		"Deadline":         inv.Deadline.AsTime(),
		"CreateRequestId":  requestID,
		"ProducerResource": inv.ProducerResource,
		"Tags":             inv.Tags,
		"Properties":       spanutil.Compressed(pbutil.MustMarshal(inv.Properties)),
		"Sources":          spanutil.Compressed(pbutil.MustMarshal(inv.Sources)),
		"IsSourcesFinal":   spanner.NullBool{Valid: inv.SourcesFinal, Bool: inv.SourcesFinal},
		"BaselineId":       inv.BaselineId,
		"UninterestingTestVerdictsExpirationTime": now.Add(uninterestingTestVerdictsExpiration),
		"Submitted": spanner.NullBool{Valid: true, Bool: false},
	}

	if inv.State == pb.RootInvocation_FINALIZING || inv.State == pb.RootInvocation_FINALIZED {
		// Invocation immediately transitioning to finalizing/finalized.
		row["FinalizeStartTime"] = spanner.CommitTimestamp
	}
	if inv.State == pb.RootInvocation_FINALIZED {
		// Invocation immediately finalized.
		row["FinalizeTime"] = spanner.CommitTimestamp
	}

	if requestID != "" {
		row["CreateRequestId"] = requestID
	}
	return spanutil.InsertMap("RootInvocations", row)
}

func prepareLegacyInvocationMutation(
	ctx context.Context,
	userProvidedID, requestID string,
	now time.Time,
	inv *pb.RootInvocation,
	expectedResultsExpiration time.Duration,
) *spanner.Mutation {

	row := map[string]interface{}{
		"InvocationId":                      invocations.ID(fmt.Sprintf("root:%s", userProvidedID)),
		"Type":                              int64(invocations.Root),
		"ShardId":                           mathrand.Intn(ctx, invocations.Shards),
		"State":                             inv.State,
		"Realm":                             inv.Realm,
		"InvocationExpirationTime":          now.Add(2 * 365 * day), // unused field, but spanner schema enforce it to be not null.
		"ExpectedTestResultsExpirationTime": now.Add(expectedResultsExpiration),

		"CreateTime":        spanner.CommitTimestamp,
		"CreatedBy":         inv.Creator,
		"Deadline":          inv.Deadline.AsTime(),
		"Tags":              inv.Tags,
		"ProducerResource":  inv.ProducerResource,
		"Properties":        spanutil.Compressed(pbutil.MustMarshal(inv.Properties)),
		"InheritSources":    spanner.NullBool{Bool: false, Valid: true}, // A root invocation defines its own sources.
		"Sources":           spanutil.Compressed(pbutil.MustMarshal(inv.Sources)),
		"IsSourceSpecFinal": spanner.NullBool{Valid: inv.SourcesFinal, Bool: inv.SourcesFinal},
		"IsExportRoot":      spanner.NullBool{Bool: true, Valid: true}, // Root invocations are always export roots.
		"BaselineId":        inv.BaselineId,
	}

	if inv.State == pb.RootInvocation_FINALIZING || inv.State == pb.RootInvocation_FINALIZED {
		// Invocation immediately transitioning to finalizing/finalized.
		row["FinalizeStartTime"] = spanner.CommitTimestamp
	}
	if inv.State == pb.RootInvocation_FINALIZED {
		// Invocation immediately finalized.
		row["FinalizeTime"] = spanner.CommitTimestamp
	}

	if requestID != "" {
		row["CreateRequestId"] = requestID
	}

	return spanutil.InsertMap("Invocations", row)
}

func prepareShardMutations(userProvidedID string) []*spanner.Mutation {
	mutations := make([]*spanner.Mutation, numShards)
	for i := 0; i < numShards; i++ {
		row := map[string]interface{}{
			"RootInvocationShardId": computeRootInvocationShardID(userProvidedID, i),
			"ShardIndex":            i,
			"RootInvocationId":      invocations.ID(userProvidedID),
			"CreateTime":            spanner.CommitTimestamp,
		}
		mutations[i] = spanutil.InsertMap("RootInvocationShards", row)
	}
	return mutations
}

// computeRootInvocationShardID implements the complex shard ID generation logic
// described in the RootInvocationShards schema comments.
func computeRootInvocationShardID(userProvidedID string, shardIndex int) string {
	if shardIndex < 0 || shardIndex >= numShards {
		panic(fmt.Sprintf("shardIndex %d out of range [0, %d)", shardIndex, numShards))
	}

	// shard_step is (2^32 / N)
	const shardStep = uint32(1 << 32 / numShards)

	// shard_base is Mod(ToIntBigEndian(sha256(invocation_id)[:4]), shard_step).
	// We use the first 4 bytes of the hash.
	h := sha256.Sum256([]byte(userProvidedID))
	hashPrefixAsInt := binary.BigEndian.Uint32(h[:4])
	shardBase := hashPrefixAsInt % shardStep

	// shard_key = shard_base + shard_index * shard_step
	shardKey := shardBase + uint32(shardIndex)*shardStep

	// Format the 4-byte shardKey as an 8-character hex string.
	shardKeyBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(shardKeyBytes, shardKey)
	hexPrefix := hex.EncodeToString(shardKeyBytes)

	// Final Format: "${hex(shard_key)}:${user_provided_invocation_id}"
	return fmt.Sprintf("%s:%s", hexPrefix, userProvidedID)
}
