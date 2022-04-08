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

package execute

import (
	"context"
	"fmt"
	"sort"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
	"go.chromium.org/luci/cv/internal/tryjob/requirement"
)

type state struct {
	_kind string         `gae:"$kind,TryjobExecutionState"`
	_id   int64          `gae:"$id,1"`
	Run   *datastore.Key `gae:"$parent"`
	// EVersion is the version of this state. Start with 1.
	EVersion int64
	State    *tryjob.ExecutionState
}

func loadExecutionState(ctx context.Context, rid common.RunID) (*tryjob.ExecutionState, int64, error) {
	s := &state{Run: datastore.MakeKey(ctx, run.RunKind, string(rid))}
	switch err := datastore.Get(ctx, s); {
	case err == datastore.ErrNoSuchEntity:
		return nil, 0, nil
	case err != nil:
		return nil, 0, errors.Annotate(err, "failed to load tryjob execution state of run %q", rid).Err()
	default:
		return s.State, s.EVersion, nil
	}
}

// Do executes the tryjob requirement for a run.
//
// This function is idempotent so it is safe to retry.
func Do(ctx context.Context, r *run.Run, t *tryjob.ExecuteTryjobsPayload, shouldStop func() bool) (*tryjob.ExecuteTryjobsResult, error) {
	execState, stateVer, err := loadExecutionState(ctx, r.ID)
	switch {
	case err != nil:
		return nil, err
	case execState == nil:
		execState = &tryjob.ExecutionState{}
	}

	plan, err := prepExecutionPlan(ctx, execState, r, t.GetTryjobsUpdated(), t.GetRequirementChanged())
	if err != nil {
		return nil, err
	}
	result, err := plan.execute(ctx, r, execState)
	if err != nil {
		return nil, err
	}

	var innerErr error
	err = datastore.RunInTransaction(ctx, func(c context.Context) (err error) {
		defer func() { innerErr = err }()
		switch _, latestStateVer, err := loadExecutionState(ctx, r.ID); {
		case err != nil:
			return err
		case latestStateVer != stateVer:
			return errors.Reason("execution state has changed. before: %d, current: %d", stateVer, latestStateVer).Tag(transient.Tag).Err()
		default:
			s := &state{
				Run:      datastore.MakeKey(ctx, run.RunKind, string(r.ID)),
				EVersion: latestStateVer + 1,
				State:    execState,
			}
			return errors.Annotate(datastore.Put(ctx, s), "failed to save execution state").Tag(transient.Tag).Err()
		}
	}, nil)

	switch {
	case innerErr != nil:
		return nil, innerErr
	case err != nil:
		return nil, errors.Annotate(err, "failed to commit transaction").Tag(transient.Tag).Err()
	default:
		return result, nil
	}
}

type tryjobExecutionBundle struct {
	defintion *tryjob.Definition
	execution *tryjob.ExecutionState_Execution
}

type plan struct {
	// Trigger a new attempt for provided execution.
	//
	// typically due to new tryjob definition or retrying failed tryjobs.
	triggerNewAttempt []tryjobExecutionBundle

	// Discard the tryjob execution is no longer needed.
	//
	// Typically due to tryjob definition is removed in Project Config.
	discard []struct {
		tryjobExecutionBundle
		reason string
	}
}

// prepExecutionPlan updates the states and computes a plan in order to
// fulfill the requirement.
func prepExecutionPlan(ctx context.Context, execState *tryjob.ExecutionState, r *run.Run, tryjobsUpdated []int64, reqmtChanged bool) (*plan, error) {
	switch {
	case len(tryjobsUpdated) > 0 && reqmtChanged:
		panic(fmt.Errorf("the executor can't handle requirement update and tryjobs update at the same time"))
	case len(tryjobsUpdated) > 0:
		tryjobs := make([]*tryjob.Tryjob, len(tryjobsUpdated))
		for i, tjid := range tryjobsUpdated {
			tryjobs[i] = &tryjob.Tryjob{ID: common.TryjobID(tjid)}
		}
		if err := datastore.Get(ctx, tryjobs); err != nil {
			return nil, errors.Annotate(err, "failed to load tryjobs").Tag(transient.Tag).Err()
		}
		// TODO(robertocn): update the state and compute the plan
		return &plan{}, nil
	case reqmtChanged:
		curReqmt, targetReqmt := execState.GetRequirement(), r.Tryjobs.GetRequirement()
		if targetReqmt.GetVersion() <= curReqmt.GetVersion() {
			logging.Errorf(ctx, "Tryjob executor is executing requirement that is either later or equal to the requested requirement version. current: %d, got: %d ", targetReqmt.GetVersion(), curReqmt.GetVersion())
			return nil, nil
		}
		reqmtDiff := requirement.Diff(curReqmt, targetReqmt)
		ret := &plan{}
		newTryjobExecutionBundles := make([]tryjobExecutionBundle, 0, len(targetReqmt.GetDefinitions()))

		for i, def := range curReqmt.GetDefinitions() {
			curExecution := execState.GetExecutions()[i]
			switch {
			case reqmtDiff.RemovedDefs.Has(def):
				ret.discard = append(ret.discard, struct {
					tryjobExecutionBundle
					reason string
				}{
					tryjobExecutionBundle{
						defintion: def,
						execution: curExecution,
					},
					"tryjob is no longer required in Project Config",
				})
			case reqmtDiff.ChangedDefs.Has(def):
				newTryjobExecutionBundles = append(newTryjobExecutionBundles, tryjobExecutionBundle{
					defintion: reqmtDiff.ChangedDefs[def],
					execution: curExecution,
				})
			default:
				newTryjobExecutionBundles = append(newTryjobExecutionBundles, tryjobExecutionBundle{
					defintion: def,
					execution: curExecution,
				})
			}
		}

		for def := range reqmtDiff.AddedDefs {
			bundle := tryjobExecutionBundle{
				defintion: def,
				execution: &tryjob.ExecutionState_Execution{},
			}
			newTryjobExecutionBundles = append(newTryjobExecutionBundles, bundle)
			ret.triggerNewAttempt = append(ret.triggerNewAttempt, bundle)
		}
		if len(newTryjobExecutionBundles) != len(targetReqmt.GetDefinitions()) {
			return nil, errors.Reason("impossible. The new executions after applying"+
				" the latest requirement has nonequivalent number of defintions/"+
				"executions to the number definitions in target requirement. got: %d, "+
				"target: %d", len(newTryjobExecutionBundles),
				len(targetReqmt.GetDefinitions())).Err()
		}
		reconcileTryjobExecutionBundles(newTryjobExecutionBundles, targetReqmt.GetDefinitions())

		execState.Requirement = targetReqmt
		execState.Executions = execState.Executions[:0]
		for _, bundle := range newTryjobExecutionBundles {
			execState.Executions = append(execState.Executions, bundle.execution)
		}
		return ret, nil
	default:
		panic(fmt.Errorf("the executor is called without any update on either tryjobs or requirement"))
	}
}

// reconcileTryjobExecutionBundles sorts bundles by target definitions.
func reconcileTryjobExecutionBundles(bundles []tryjobExecutionBundle, targetDefs []*tryjob.Definition) error {
	targetDefsToIndices := make(map[*tryjob.Definition]int, len(targetDefs))
	for i, def := range targetDefs {
		targetDefsToIndices[def] = i
	}
	for _, bundle := range bundles {
		if _, ok := targetDefsToIndices[bundle.defintion]; !ok {
			return errors.Reason("definition %s is't present in the target definition", bundle.defintion).Err()
		}
	}
	sort.Slice(bundles, func(i, j int) bool {
		return targetDefsToIndices[bundles[i].defintion] < targetDefsToIndices[bundles[j].defintion]
	})
	return nil
}

// execute executes the plan and mutate the state.
func (p plan) execute(ctx context.Context, r *run.Run, execState *tryjob.ExecutionState) (*tryjob.ExecuteTryjobsResult, error) {
	panic("implement")
}
