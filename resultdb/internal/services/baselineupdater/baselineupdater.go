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

// Package baselineupdater marks test variants from an invocation as submitted by
// adding the test variants to the set of tests for its baseline identifier.
package baselineupdater

import (
	"context"
	"fmt"

	"cloud.google.com/go/spanner"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/proto/mask"

	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/internal/tasks/taskspb"
	tr "go.chromium.org/luci/resultdb/internal/testresults"

	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"

	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/auth/realms"
	"go.chromium.org/luci/server/span"
	"go.chromium.org/luci/server/tq"
)

// MarkSubmittedTasks describes how to route mark submitted tasks.
var MarkSubmittedTasks = tq.RegisterTaskClass(tq.TaskClass{
	ID:            "mark-inv-submitted",
	Prototype:     &taskspb.MarkInvocationSubmitted{},
	Kind:          tq.Transactional,
	Queue:         "marksubmitted",                 // use a dedicated queue
	RoutingPrefix: "/internal/tasks/marksubmitted", // for routing to "baselineupdater" service
})

func Schedule(ctx context.Context, invID string) {
	tq.MustAddTask(ctx, &tq.Task{
		Payload: &taskspb.MarkInvocationSubmitted{InvocationId: invID},
		Title:   invID,
	})
}

// InitServer initializes a baselineupdator server.
func InitServer(srv *server.Server) {
	// init() below takes care of everything.
}

func init() {
	MarkSubmittedTasks.AttachHandler(func(ctx context.Context, msg proto.Message) error {
		task := msg.(*taskspb.MarkInvocationSubmitted)
		return tryMarkInvocationSubmitted(ctx, invocations.ID(task.InvocationId))
	})
}

// Marking an invocation is asynchronous. Invocations must be finalized prior
// to it being marked submitted. Non-finalized invocations will return a
// non successful return and the task will be retried.
//
// When an invocation is marked submitted, all test variants from that invocation
// are added to the set of test variants for the invocation's baseline. In other
// words, the set of tests expected to run for a baseline are updated with the
// test variants from the provided invocation. Adding all test variants
// from an invocation to its baseline are done recursively.
//
// For example, if invocation A for baseline "try:linux-rel" is finalized with
// test A and B and "try:linux-rel" has A and C in its set of test variants,
// this call would update the final set of test variants to (A, B and C).
//
// Marking an invocation submitted also updates the Baselines table with new
// baselines.
func tryMarkInvocationSubmitted(ctx context.Context, invID invocations.ID) error {
	// A non-finalized invocation cannot be reached from a finalized invocation.
	inv, err := shouldMarkSubmitted(ctx, invID)
	if err != nil {
		return err
	}

	if err = markBaselineNew(ctx, inv); err != nil {
		return err
	}

	return markInvocationSubmitted(ctx, inv)
}

// shouldMarkSubmitted returns an error if the invocation is ready to be marked
// as submitted. Otherwise returns the invocation object.
func shouldMarkSubmitted(ctx context.Context, invID invocations.ID) (*pb.Invocation, error) {
	ctx, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	inv, err := invocations.Read(ctx, invID)
	if err != nil {
		return nil, err
	}

	// all sub invocations should be finalized if the parent invocation is finalized.
	if inv.State != pb.Invocation_FINALIZED {
		return nil, fmt.Errorf("the invocation is not yet finalized")
	}

	return inv, nil
}

// markBaselineNew adds the baseline to the Baselines table if it's not present
// in the BaselineTestVariants table.
// Baseline IDs in the Baselines table mean that they are in a start-up state
// and QueryNewTestVariants will be unable to process requests for those Baselines
// until they are ejected from the table, which takes 72 hours.
func markBaselineNew(ctx context.Context, inv *pb.Invocation) error {
	_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
		project, _ := realms.Split(inv.Realm)
		baselineID := inv.BaselineId

		var (
			ptrProject    string
			ptrBaselineID string
		)

		key := spanner.Key{project, baselineID}
		err := spanutil.ReadRow(ctx, "Baselines", key, map[string]any{
			"Project":    &ptrProject,
			"BaselineId": &ptrBaselineID,
		})
		if err != nil {
			if spanner.ErrCode(err) == codes.NotFound {
				// If the baseline does not exist, write it in. This gives it
				// the 3 day grace period for spinning up.
				row := map[string]any{
					"Project":         project,
					"BaselineId":      baselineID,
					"LastUpdatedTime": spanner.CommitTimestamp,
					"CreationTime":    spanner.CommitTimestamp,
				}
				span.BufferWrite(ctx, spanutil.InsertMap("Baselines", row))
			} else {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return err
	}
	return nil
}

func markInvocationSubmitted(ctx context.Context, inv *pb.Invocation) error {
	invID, err := pbutil.ParseInvocationName(inv.Name)
	if err != nil {
		return err
	}
	baselineID := inv.BaselineId
	project, _ := realms.Split(inv.Realm)

	masks := mask.MustFromReadMask(&pb.TestResult{},
		"test_id",
		"variant_hash",
	)

	idSet := make([]invocations.ID, 0)
	idSet = append(idSet, invocations.ID(invID))
	for _, inclInv := range inv.IncludedInvocations {
		includedInvID, err := pbutil.ParseInvocationName(inclInv)
		if err != nil {
			return err
		}
		idSet = append(idSet, invocations.ID(includedInvID))
	}
	q := &tr.Query{
		Predicate:     &pb.TestResultPredicate{},
		PageSize:      0,
		InvocationIDs: invocations.NewIDSet(idSet...),
		Mask:          masks,
	}

	rCtx, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	// Cloud Spanner limits 40k mutations per transaction. We have 5 columns to
	// write to per row, so we have a 8k limit per transaction.
	limit := 8000

	// This will sequentially load results and process them when we reach mutation
	// limits. This is not the quickest way to process the results and has room
	// for optimization.
	ms := make([]*spanner.Mutation, 0)
	err = q.Run(rCtx, func(tr *pb.TestResult) error {
		row := map[string]any{
			"Project":     project,
			"BaselineId":  baselineID,
			"TestId":      tr.TestId,
			"VariantHash": tr.VariantHash,
			"LastUpdated": spanner.CommitTimestamp,
		}
		ms = append(ms, spanutil.InsertOrUpdateMap("BaselineTestVariants", row))

		if len(ms) >= limit {
			_, err := span.ReadWriteTransaction(ctx, func(rwCtx context.Context) error {
				span.BufferWrite(rwCtx, ms...)
				return nil
			})
			if err != nil {
				return err
			}
			ms = make([]*spanner.Mutation, 0)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Insert remaining test variants as a final write transaction.
	if len(ms) > 0 {
		_, err := span.ReadWriteTransaction(ctx, func(rwCtx context.Context) error {
			span.BufferWrite(rwCtx, ms...)
			return nil
		})
		if err != nil {
			return err
		}
	}

	return nil
}
