// Copyright 2025 The LUCI Authors.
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

package workunits

import (
	"context"
	"strings"

	"cloud.google.com/go/spanner"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/resultdb/internal/invocations/invocationspb"
	"go.chromium.org/luci/resultdb/internal/rootinvocations"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

// parseRootInvocationID extracts the root invocation ID from a
// RootInvocationShardId.
func parseRootInvocationID(shardID string) (string, error) {
	parts := strings.SplitN(shardID, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", errors.Reason("invalid RootInvocationShardId format: %q", shardID).Err()
	}
	return parts[1], nil
}

// readColumns reads the specified columns from a work unit Spanner row.
// If the work unit does not exist, the returned error is annotated with
// NotFound GRPC code.
// For ptrMap see ReadRow comment in span/util.go.
func readColumns(ctx context.Context, rootInvocationID, workUnitID string, ptrMap map[string]any) error {
	if rootInvocationID == "" {
		return errors.New("rootInvocationID is unspecified")
	}
	if workUnitID == "" {
		return errors.New("workUnitID is unspecified")
	}
	shardID := rootinvocations.RootInvocationShardIDForWorkUnit(rootInvocationID, workUnitID)
	key := spanner.Key{shardID, workUnitID}

	err := spanutil.ReadRow(ctx, "WorkUnits", key, ptrMap)
	switch {
	case spanner.ErrCode(err) == codes.NotFound:
		return appstatus.Attachf(err, codes.NotFound, "%s not found", pbutil.WorkUnitName(rootInvocationID, workUnitID))

	case err != nil:
		return errors.Fmt("failed to fetch %s: %w", pbutil.WorkUnitName(rootInvocationID, workUnitID), err)

	default:
		return nil
	}
}

// readMulti reads multiple work units from Spanner.
func readMulti(ctx context.Context, rootInvocationID string, workUnitIDs []string, f func(wu *WorkUnitRow) error) error {
	if len(workUnitIDs) == 0 {
		return nil
	}

	cols := []string{
		"RootInvocationShardId",
		"WorkUnitId",
		"ParentWorkUnitId",
		"ShardId",
		"State",
		"Realm",
		"CreateTime",
		"CreatedBy",
		"FinalizeStartTime",
		"FinalizeTime",
		"Deadline",
		"CreateRequestId",
		"ProducerResource",
		"Tags",
		"Properties",
		"Instructions",
		"ExtendedProperties",
	}

	keys := spanner.KeySets()
	for _, workUnitID := range workUnitIDs {
		keys = spanner.KeySets(spanner.Key{
			rootinvocations.RootInvocationShardIDForWorkUnit(rootInvocationID, workUnitID),
			workUnitID,
		})
	}

	var b spanutil.Buffer
	return span.Read(ctx, "WorkUnits", keys, cols).Do(func(row *spanner.Row) error {
		wu := &WorkUnitRow{}

		var (
			rootInvocationShardID string
			properties            spanutil.Compressed
			instructions          spanutil.Compressed
			extendedProperties    spanutil.Compressed
		)

		dest := []any{
			&rootInvocationShardID,
			&wu.WorkUnitId,
			&wu.ParentWorkUnitId,
			&wu.ShardId,
			&wu.State,
			&wu.Realm,
			&wu.CreateTime,
			&wu.CreatedBy,
			&wu.FinalizeStartTime,
			&wu.FinalizeTime,
			&wu.Deadline,
			&wu.CreateRequestId,
			&wu.ProducerResource,
			&wu.Tags,
			&properties,
			&instructions,
			&extendedProperties,
		}

		if err := b.FromSpanner(row, dest...); err != nil {
			return err
		}

		rootInvocationID, err := parseRootInvocationID(rootInvocationShardID)
		if err != nil {
			// This should not happen for valid data.
			return errors.Fmt("parse root invocation id from shard id %v %q", err, rootInvocationShardID)
		}
		wu.RootInvocationId = rootInvocationID

		if len(properties) > 0 {
			wu.Properties = &structpb.Struct{}
			if err := proto.Unmarshal(properties, wu.Properties); err != nil {
				return err
			}
		}

		if len(instructions) > 0 {
			wu.Instructions = &pb.Instructions{}
			if err := proto.Unmarshal(instructions, wu.Instructions); err != nil {
				return err
			}
			// TODO: attach instruction name.
		}

		if len(extendedProperties) > 0 {
			internalExtendedProperties := &invocationspb.ExtendedProperties{}
			if err := proto.Unmarshal(extendedProperties, internalExtendedProperties); err != nil {
				return errors.Fmt("failed to unmarshal ExtendedProperties for work unit %s:%s: %w", wu.RootInvocationId, wu.WorkUnitId, err)
			}
			wu.ExtendedProperties = internalExtendedProperties.ExtendedProperties
		}

		return f(wu)
	})
}

// Read reads one work unit from Spanner.
// If the work unit does not exist, the returned error is annotated with
// NotFound GRPC code.
func Read(ctx context.Context, rootInvocationID, workUnitID string) (*WorkUnitRow, error) {
	var ret *WorkUnitRow
	err := readMulti(ctx, rootInvocationID, []string{workUnitID}, func(wu *WorkUnitRow) error {
		ret = wu
		return nil
	})

	switch {
	case err != nil:
		return nil, err
	case ret == nil:
		return nil, appstatus.Errorf(codes.NotFound, "%s not found", pbutil.WorkUnitName(rootInvocationID, workUnitID))
	default:
		return ret, nil
	}
}
