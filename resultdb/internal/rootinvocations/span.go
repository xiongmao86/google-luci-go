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

	// shardIdRange is the range for the ShardId column in the RootInvocations
	// and Invocations tables, used for preventing hotspots in global secondary indexes.
	shardIdRange = 1024

	day = 24 * time.Hour

	// Delete Invocations row after this duration since invocation creation.
	invocationExpirationDuration = 2 * 365 * day // 2 y

	// By default, finalize the invocation 2d after creation if it is still
	// incomplete.
	defaultInvocationDeadlineDuration = 2 * day
)

type WriteOptions struct {
	// Duration since invocation creation after which to delete expected test
	// results.
	ExpectedResultsExpiration time.Duration
}

// CreateRootInvocationInTransaction inserts a new root invocation and its corresponding
// legacy invocation record into Spanner within the given transaction. It also creates
// the necessary sharding records. This "dual write" ensures data consistency.
//
// Parameters:
//   - ctx: The context for the operation.
//   - tx: The Spanner read-write transaction.
//   - userProvidedID: The user-provided unique ID for the new root invocation.
//   - requestID: The idempotency key for the creation request.
//   - creator: The LUCI identity of the user/service creating the invocation.
//   - inv: The RootInvocation protobuf message from the RPC request.
//
// Returns the fully formatted RootInvocationId and an error if one occurred.
func WriteRootInvocation(
	ctx context.Context,
	userProvidedID, requestID, creator string,
	inv *pb.RootInvocation,
	opts WriteOptions,
) error {

	// 1. Prepare common data and keys.
	now := clock.Now(ctx).UTC()
	fullInv := proto.Clone(inv).(*pb.RootInvocation)
	if fullInv.State == pb.RootInvocation_STATE_UNSPECIFIED {
		fullInv.State = pb.RootInvocation_ACTIVE
	}
	if fullInv.State != pb.RootInvocation_FINALIZING && fullInv.State != pb.RootInvocation_ACTIVE {
		// validateCreateInvocationRequest should have rejected any other states.
		panic("do not create invocations in states other than active or finalizing")
	}
	fullInv.Creator = creator
	if fullInv.Deadline == nil {
		fullInv.Deadline = pbutil.MustTimestampProto(now.Add(defaultInvocationDeadlineDuration))
	}
	pbutil.NormalizeRootInvocation(fullInv)

	// 2. Prepare data for the RootInvocations table.
	rootInvMutation, err := prepareRootInvocationMutation(
		ctx,
		userProvidedID,
		requestID,
		now,
		fullInv,
		opts.ExpectedResultsExpiration,
	)
	if err != nil {
		return fmt.Errorf("prepare RootInvocations mutation: %w", err)
	}

	// 3. Prepare data for the Invocations table (legacy compatibility).
	invMutation, err := prepareLegacyInvocationMutation(
		ctx,
		userProvidedID,
		requestID,
		now,
		fullInv,
	)
	if err != nil {
		return fmt.Errorf("prepare Invocations mutation: %w", err)
	}

	// 4. Prepare data for the RootInvocationShards table.
	shardMutations, err := prepareShardMutations(userProvidedID)
	if err != nil {
		return fmt.Errorf("prepare RootInvocationShards mutations: %w", err)
	}

	// 5. Buffer all mutations to be committed atomically.
	mutations := []*spanner.Mutation{rootInvMutation, invMutation}
	mutations = append(mutations, shardMutations...)

	span.BufferWrite(ctx, mutations...)
	return nil
}

// prepareRootInvocationMutation creates the mutation for the RootInvocations table.
func prepareRootInvocationMutation(
	ctx context.Context,
	userProvidedID, requestID string,
	now time.Time,
	inv *pb.RootInvocation,
	uninterestingTestVerdictsExpiration time.Duration,
) (*spanner.Mutation, error) {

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
	return spanutil.InsertMap("RootInvocations", row), nil
}

// prepareLegacyInvocationMutation creates the mutation for the legacy Invocations table.
func prepareLegacyInvocationMutation(
	ctx context.Context,
	userProvidedID, requestID string,
	now time.Time,
	inv *pb.RootInvocation,
) (*spanner.Mutation, error) {

	row := map[string]interface{}{
		"InvocationId":             invocations.ID(fmt.Sprintf("root:%s", userProvidedID)),
		"Type":                     int64(invocations.Root),
		"ShardId":                  mathrand.Intn(ctx, invocations.Shards),
		"State":                    inv.State,
		"Realm":                    inv.Realm,
		"InvocationExpirationTime": now.Add(invocationExpirationDuration),
		"CreateTime":               spanner.CommitTimestamp,
		"CreatedBy":                inv.Creator,
		"Deadline":                 inv.Deadline.AsTime(),
		"Tags":                     inv.Tags,
		"ProducerResource":         inv.ProducerResource,
		"Properties":               spanutil.Compressed(pbutil.MustMarshal(inv.Properties)),
		"InheritSources":           spanner.NullBool{Bool: false, Valid: true}, // A root invocation defines its own sources.
		"Sources":                  spanutil.Compressed(pbutil.MustMarshal(inv.Sources)),
		"IsSourceSpecFinal":        spanner.NullBool{Valid: inv.SourcesFinal, Bool: inv.SourcesFinal},
		"IsExportRoot":             spanner.NullBool{Bool: true, Valid: true}, // Root invocations are always export roots.
		"BaselineId":               inv.BaselineId,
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

	return spanutil.InsertMap("Invocations", row), nil
}

// prepareShardMutations creates all mutations for the RootInvocationShards table.
func prepareShardMutations(userProvidedID string) ([]*spanner.Mutation, error) {
	mutations := make([]*spanner.Mutation, numShards)
	for i := 0; i < numShards; i++ {
		row := map[string]interface{}{
			"RootInvocationShardId": computeRootInvocationShardID(userProvidedID, i),
			"ShardIndex":            i,
			"RootInvocationId":      userProvidedID,
			"CreateTime":            spanner.CommitTimestamp,
		}
		mutations[i] = spanutil.InsertMap("RootInvocationShards", row)
	}
	return mutations, nil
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
