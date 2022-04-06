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
	"strings"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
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
func Do(ctx context.Context, r *run.Run, t *tryjob.ExecuteTryjobsPayload, shouldStop func() bool) error {
	execState, stateVer, err := loadExecutionState(ctx, r.ID)
	switch {
	case err != nil:
		return err
	case execState == nil:
		execState = &tryjob.ExecutionState{}
	}

	plan, err := prepExecutionPlan(ctx, execState, r, t.GetTryjobsUpdated(), t.GetRequirementChanged())
	if err != nil {
		return err
	}
	if err := plan.execute(ctx, r, execState); err != nil {
		return err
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
		return innerErr
	case err != nil:
		return errors.Annotate(err, "failed to commit transaction").Tag(transient.Tag).Err()
	default:
		return nil
	}
}

type plan struct {
	// new tryjob to trigger due to new builder in requirement.
	trigger []*tryjob.Definition

	// retry the existing tryjob due to transient failure.
	retry map[*tryjob.Definition]*tryjob.ExecutionState_Execution

	// discard the tryjob due to the builder is removed in the Project Config.
	discarded map[*tryjob.Definition]*tryjob.ExecutionState_Execution
}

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
		// TODO(yiwzhang): compute the plan
		return &plan{}, nil
	default:
		panic(fmt.Errorf("the executor is called without any update on either tryjobs or requirement"))
	}
}

// execute executes the plan and mutate the state.
func (p plan) execute(ctx context.Context, r *run.Run, execState *tryjob.ExecutionState) error {
	panic("implement")
}

func composeReason(builds []string) string {
	return fmt.Sprintf("the following tyjobs failed:\n - %s\nand cannot be retried", strings.Join(builds, "\n - "))
}

// getRetries gets the tryjobs to retry if quotas allow.
//
// It updates the execState status if the tryjobs cannot be retried.
func getRetries(execState *tryjob.ExecutionState, failedTryjobs []*tryjob.Tryjob) map[*tryjob.Definition]*tryjob.ExecutionState_Execution {
	if len(failedTryjobs) == 0 {
		panic(fmt.Errorf("getRetries called with zero failed tryjobs"))
	}
	failedBuilds := make([]string, 0, len(failedTryjobs))
	buildsOverQuota := make([]string, 0, len(failedTryjobs))
	defer func() {
		switch {
		case execState.SummaryStatus != tryjob.ExecutionState_FAILED:
		case execState.FailureReason == "":
		case len(buildsOverQuota) > 0:
			execState.FailureReason = fmt.Sprintf("%s due to per tryjob retry quota", composeReason(buildsOverQuota))
		default:
			execState.FailureReason = fmt.Sprintf("%s due to global (per-run) retry quota", composeReason(failedBuilds))
		}
	}()
	if execState.GetRequirement().RetryConfig == nil {
		execState.SummaryStatus = tryjob.ExecutionState_FAILED
		execState.FailureReason = "tryjobs failed and no retries are allowed"
		return nil
	}

	failedTryjobIDs := make(map[common.TryjobID]*tryjob.Tryjob)
	for _, tj := range failedTryjobs {
		failedTryjobIDs[tj.ID] = tj
	}

	var totalUsedQuota int32
	requiredRetries := make(map[*tryjob.Definition]*tryjob.ExecutionState_Execution)
	for i, exec := range execState.Executions {
		if !execState.Requirement.Definitions[i].Critical {
			continue
		}
		for _, att := range exec.Attempts {
			tj, present := failedTryjobIDs[common.TryjobID(att.TryjobId)]
			if !present {
				continue
			}
			switch {
			case tj.Status == tryjob.Status_CANCELLED:
				exec.UsedQuota += execState.GetRequirement().GetRetryConfig().GetTimeoutWeight()
			case tj.Status == tryjob.Status_ENDED && tj.Result.Status == tryjob.Result_FAILED_PERMANENTLY:
				exec.UsedQuota += execState.GetRequirement().GetRetryConfig().GetFailureWeight()
			case tj.Status == tryjob.Status_ENDED && tj.Result.Status == tryjob.Result_FAILED_TRANSIENTLY:
				exec.UsedQuota += execState.GetRequirement().GetRetryConfig().GetTransientFailureWeight()
			default:
				panic(fmt.Errorf("getRetries called with non-failing tryjobs"))
			}
			failedBuilds = append(failedBuilds, tj.ExternalID.MustURL())
			if exec.GetUsedQuota() >= execState.GetRequirement().GetRetryConfig().GetSingleQuota() {
				execState.SummaryStatus = tryjob.ExecutionState_FAILED
				buildsOverQuota = append(buildsOverQuota, tj.ExternalID.MustURL())
			}
			requiredRetries[execState.Requirement.Definitions[i]] = exec
			break
		}
		totalUsedQuota += exec.GetUsedQuota()
	}
	if totalUsedQuota > execState.GetRequirement().GetRetryConfig().GetGlobalQuota() {
		execState.SummaryStatus = tryjob.ExecutionState_FAILED
	}
	if execState.SummaryStatus == tryjob.ExecutionState_FAILED {
		return nil
	}
	return requiredRetries
}
