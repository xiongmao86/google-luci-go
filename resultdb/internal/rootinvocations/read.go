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

package rootinvocations

import (
	"context"
	"fmt"
	"strings"

	"cloud.google.com/go/spanner"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/pbutil"

	pb "go.chromium.org/luci/resultdb/proto/v1"
)

// ReadColumns reads the specified columns from an invocation Spanner row.
// If the invocation does not exist, the returned error is annotated with
// NotFound GRPC code.
// For ptrMap see ReadRow comment in span/util.go.
func ReadColumns(ctx context.Context, id invocations.ID, ptrMap map[string]any) error {
	if id == "" {
		return errors.New("id is unspecified")
	}
	err := spanutil.ReadRow(ctx, "RootInvocations", id.Key(), ptrMap)
	switch {
	case spanner.ErrCode(err) == codes.NotFound:
		return appstatus.Attachf(err, codes.NotFound, "%s not found", id.Name())

	case err != nil:
		return errors.Fmt("failed to fetch %s: %w", id.Name(), err)

	default:
		return nil
	}
}

// ReadMask defines which fields of an invocation to read.
type ReadMask int

const (
	// AllFields reads all invocation properties.
	AllFields ReadMask = iota
	// ExcludeExtendedProperties reads all invocation fields except extended properties.
	ExcludeExtendedProperties
)

// readMulti reads multiple root invocations from Spanner.
// This is the new function analogous to your existing `readMulti`.
func readMulti(ctx context.Context, ids invocations.IDSet, f func(id invocations.ID, inv *pb.RootInvocation) error) error {
	if len(ids) == 0 {
		return nil
	}

	cols := []string{
		"ri.RootInvocationId",
		"ri.State",
		"ri.CreatedBy",
		"ri.CreateTime",
		"ri.FinalizeStartTime",
		"ri.FinalizeTime",
		"ri.Deadline",
		"ri.Tags",
		"ri.ProducerResource",
		"ri.Realm",
		"ri.Properties",
		"ri.Sources",
		"ri.IsSourcesFinal",
		"ri.BaselineId",
	}

	st := spanner.NewStatement(fmt.Sprintf(`
		SELECT
		 %s
		FROM RootInvocations ri
		WHERE ri.RootInvocationId IN UNNEST(@invIDs)
	`, strings.Join(cols, ",")))

	st.Params = map[string]interface{}{
		"invIDs": ids,
	}

	var b spanutil.Buffer
	return spanutil.Query(ctx, st, func(row *spanner.Row) error {
		var id invocations.ID
		inv := &pb.RootInvocation{}

		var (
			properties spanutil.Compressed
			sources    spanutil.Compressed
		)

		dest := []any{
			&id,
			&inv.State,
			&inv.Creator,
			&inv.CreateTime,
			&inv.FinalizeStartTime,
			&inv.FinalizeTime,
			&inv.Deadline,
			&inv.Tags,
			&inv.ProducerResource,
			&inv.Realm,
			&properties,
			&sources,
			&inv.SourcesFinal,
			&inv.BaselineId,
		}

		if err := b.FromSpanner(row, dest...); err != nil {
			return err
		}

		// Populate proto fields from Spanner data.
		inv.Name = pbutil.RootInvocationName(string(id))
		inv.RootInvocationId = string(id)

		// Unmarshal compressed/structured fields.
		if len(properties) > 0 {
			inv.Properties = &structpb.Struct{}
			if err := proto.Unmarshal(properties, inv.Properties); err != nil {
				return errors.Annotate(err, "failed to unmarshal Properties for root invocation %q", id).Err()
			}
		}

		if len(sources) > 0 {
			inv.Sources = &pb.Sources{}
			if err := proto.Unmarshal(sources, inv.Sources); err != nil {
				return errors.Annotate(err, "failed to unmarshal Sources for root invocation %q", id).Err()
			}
		}

		return f(id, inv)
	})
}

// Read reads one root invocation from Spanner.
// If the invocation does not exist, the returned error is annotated with
// NotFound GRPC code.
func Read(ctx context.Context, id invocations.ID) (*pb.RootInvocation, error) {
	var ret *pb.RootInvocation
	err := readMulti(ctx, invocations.NewIDSet(id), func(id invocations.ID, inv *pb.RootInvocation) error {
		ret = inv
		return nil
	})

	switch {
	case err != nil:
		return nil, err
	case ret == nil:
		return nil, appstatus.Errorf(codes.NotFound, "%s not found", pbutil.RootInvocationName(string(id)))
	default:
		return ret, nil
	}
}
