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

package finalizer

import (
	"context"

	"cloud.google.com/go/spanner"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/resultdb/internal/rootinvocations"
	"go.chromium.org/luci/resultdb/internal/workunits"
)

type sweepWorkUnitsForFinalizationOptions struct {
	batchSize int
}

// sweepWorkUnitsForFinalization implements the batch-based finalizer for work units.
// Invariants:
// 1. Never enter a state that a finalizing work unit has empty finalizerCandidateTime, and all children are finalized.
// 2. Only transition a work unit to finalized when it has no active/finalizing children.
// Pre-requisites
// 1. finalizing/finalized work units can not be un-finalized
// 2. parentage is immuntable
// 3. work unit structure is tree, (no loop, single parent per work unit)
// What this function does
// 1. finalize all work unit that are ready to finalized recursively from leaves
// 2. Clear the finalizerCandidateTime in work units which is not ready to be finalized
// (work unit can be ready after the read phase end, the candidate time won't be reset in that case)
// Handling transient failures (retry)
func sweepWorkUnitsForFinalization(ctx context.Context, rootInvID rootinvocations.ID, seq int64, opts sweepWorkUnitsForFinalizationOptions) error {
	// 1. Concurrency Check and State Reset.
	// In a transaction, check if we are the designated task for this sweep. If the
	// sequence number on the root invocation is different, it means a newer sweep
	// has been scheduled, so this task is stale and should exit.
	// If the sequence numbers match, reset the pending flag so that new finalization
	// requests can trigger a future sweep.
	isStaleTask := false
	_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
		_, currentSeq, err := rootinvocations.ReadFinalizerState(ctx, rootInvID)
		if err != nil {
			return err
		}

		if currentSeq != seq {
			isStaleTask = true
			return nil
		}

		span.BufferWrite(ctx, rootinvocations.ResetFinalizerSweep(rootInvID))
		return nil
	})

	if err != nil {
		return errors.Fmt("check and reset finalizer sweep: %w", err)
	}
	if isStaleTask {
		//stale task: a newer finalizer sweep has been scheduled
		logging.Warningf(ctx, "Exiting stale finalizer task for %s (task seq: %d)", rootInvID.Name(), seq)
		return nil
	}

	ineligibleCandidates, workUnitsToFinalize, err := readCandidateWorkUnits(ctx, rootInvID)
	if err != nil {
		return errors.Fmt("read candidate work units: %w", err)
	}
	logging.Infof(ctx, "Finalizing %d work units for %s...", len(workUnitsToFinalize), rootInvID.Name())

	batches := batch(workUnitsToFinalize, opts.batchSize)
	for _, finalizeBatch := range batches {
		// 2b. Read-Write Phase: Apply the updates found in the read-only phase.
		_, err = span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			mutations := []*spanner.Mutation{}

			// query finalizing parents and set the finalizerCandidateTime
			// what are the parents of finalizeBatch
			// TODO: find parents.
			// Parent can be active, finalizing, or finalized. Blindly set the finalizerCandidateTime, to avoid read lock.
			// Parentage is immuntable we can use the parent read from previous read only transaction.

			for _, idWithParent := range finalizeBatch {
				if idWithParent.Parent == (workunits.ID{}) {
					// Finalize root invocation.
					continue
				}
				mutations = append(mutations, workunits.SetFinalizerCandidateTime(idWithParent.Parent))
			}
			// finalize the ready work units.
			// set afterthe finalizer time to overwrite the candidate time set on finalize ready work unit.
			for _, idWithParent := range finalizeBatch {
				mutations = append(mutations, workunits.MarkFinalized(idWithParent.ID)...)
			}
			span.BufferWrite(ctx, mutations...)
			return nil
		})
		if err != nil {
			return errors.Fmt("write phase failed: %w", err)
		}
	}

	// a separate mutation to reset the finalizer candidate time.
	var rowCount int64
	_, err = span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
		// reset inegligible candidates
		st := workunits.ResetFinalizerCandidateTime(ineligibleCandidates)
		rowCount, err = span.Update(ctx, st)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return errors.Fmt("write phase failed: %w", err)
	}
	logging.Infof(ctx, "Finalized %d work units, %d ineligible candidates for %s", len(workUnitsToFinalize), rowCount, rootInvID.Name())

	return nil
}

type workUnitIDWithParent struct {
	ID     workunits.ID
	Parent workunits.ID
}

// Return at most maxResetBatchSize ineligibleCandidates, and at most maxFinalizeBatchSize workUnitsToFinalize.
func readCandidateWorkUnits(ctx context.Context, rootInvID rootinvocations.ID) (ineligibleCandidates []workunits.FinalizerCandidate, workUnitsToFinalize []workUnitIDWithParent, err error) {
	txn, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	// Find all work units under this root that are currently marked as candidates.
	candidates, err := workunits.QueryFinalizerCandidates(txn, rootInvID)
	if err != nil {
		return nil, nil, errors.Fmt("querying finalizer candidates: %w", err)
	}
	if len(candidates) == 0 {
		// No candidates, nothing to do in this iteration.
		// Should not happen.
		return nil, nil, nil
	}

	// contains all work units that is ready to be finalized, and the corresponding parent for each.
	workUnitsToFinalize = []workUnitIDWithParent{}
	curCandidates := extractIDSetFromCandidates(candidates)
	// In this loop
	// 1. read parent for the work units that are ready to be finalized, and add the workUnitsToFinalize list.
	// 2. recursively, checking the parent work unit for the work unit identified to ready finalized in each iteration.
	for {

		// Parents contains empty which is the parent of a root work unit, filter out the empty parent.
		readyWUs, err := workunits.ReadyToFinalize(txn, curCandidates, extractIDsFromWorkUnitIDWithParent(workUnitsToFinalize))
		if err != nil {
			return nil, nil, errors.Fmt("querying ready parents: %w", err)
		}

		if len(readyWUs) == 0 {
			break
		}
		// For work units we are about to finalize, we check whether their parents can be finalized.
		// TODO this should read all parents.
		readyIDs := readyWUs.SortedByID()
		readyWUParents, err := workunits.ReadParents(txn, readyIDs)
		if err != nil {
			return nil, nil, errors.Fmt("reading parents of work units to finalize: %w", err)
		}
		// add ready wus to workUnitsToFinalize.
		for i := range readyIDs {
			// One work unit is only possible to be added once to the workUnitsToFinalize list.
			// Because the condition for it to be added it all child finalized. It's not possible reach this state twice.
			workUnitsToFinalize = append(workUnitsToFinalize, workUnitIDWithParent{
				ID:     readyIDs[i],
				Parent: readyWUParents[i],
			})
		}
		// Next iteration will check the parent of these readyParents.
		curCandidates = workunits.NewIDSet(readyWUParents...).NonEmptyIDs()
	}

	// Exclude the work units that are ready to be finalized from the ineligible candidates.
	// Do this at end, because candidate that is not ready in the round, might becomes ready in later round.
	ineligibleCandidates = make([]workunits.FinalizerCandidate, 0, len(candidates))
	for i := range candidates {
		if !extractIDsFromWorkUnitIDWithParent(workUnitsToFinalize).Has(candidates[i].ID) {
			ineligibleCandidates = append(ineligibleCandidates, candidates[i])
		}
	}
	return ineligibleCandidates, workUnitsToFinalize, nil
}

func batch(ids []workUnitIDWithParent, batchSize int) [][]workUnitIDWithParent {
	if len(ids) == 0 {
		return nil
	}
	var batches [][]workUnitIDWithParent
	for i := 0; i < len(ids); i += batchSize {
		end := min(i+batchSize, len(ids))
		batches = append(batches, ids[i:end])
	}
	return batches
}

func extractIDsFromWorkUnitIDWithParent(ids []workUnitIDWithParent) workunits.IDSet {
	result := workunits.NewIDSet()
	for _, id := range ids {
		result.Add(id.ID)
	}
	return result
}

func extractIDSetFromCandidates(candidates []workunits.FinalizerCandidate) workunits.IDSet {
	ids := workunits.NewIDSet()
	for _, candidate := range candidates {
		ids.Add(candidate.ID)
	}
	return ids
}
