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
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/api/recipe/v1"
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
func (p plan) execute(ctx context.Context, r *run.Run, execState *tryjob.ExecutionState) (*tryjob.ExecuteTryjobsResult, error) {
	panic("implement")
}

// composeReason puts together information about failing tryjobs.
func composeReason(tryjobs []*tryjob.Tryjob) string {
	msgs := make([]string, len(tryjobs))
	for i, tj := range tryjobs {
		switch tj.Definition.ResultVisibility {
		case config.CommentLevel_COMMENT_LEVEL_RESTRICTED:
			msgs[i] = tj.ExternalID.MustURL()
		default:
			msgs[i] = fmt.Sprintf("%s\n%s\n", tj.ExternalID.MustURL(), tj.Result.GetBuildbucket().GetSummaryMarkdown())
		}
	}
	return fmt.Sprintf("The following tryjobs failed:\n  - %s", strings.Join(msgs, "\n  - "))
}

// getRetries gets the tryjobs to retry if quotas allow.
//
// It updates the execState status if the tryjobs cannot be retried.
func getRetries(ctx context.Context, execState *tryjob.ExecutionState, failedTryjobs []*tryjob.Tryjob) map[*tryjob.Definition]*tryjob.ExecutionState_Execution {
	if len(failedTryjobs) == 0 {
		panic(fmt.Errorf("getRetries called with zero failed tryjobs"))
	}

	// Tryjobs that would fail the Run, unless retried and successful.
	runFailingTryjobs := make([]*tryjob.Tryjob, 0)
	defer func() {
		if execState.Status == tryjob.ExecutionState_FAILED {
			execState.FailureReason = composeReason(runFailingTryjobs)
		}
	}()

	if execState.GetRequirement().RetryConfig == nil {
		for _, tj := range failedTryjobs {
			if tj.Definition.Critical {
				runFailingTryjobs = append(runFailingTryjobs, tj)
			}
		}
		if len(runFailingTryjobs) > 0 {
			logging.Infof(ctx, "tryjobs cannnot be retried because retry is not configured")
			execState.Status = tryjob.ExecutionState_FAILED
		}
		return nil
	}

	failedTryjobIDs := make(map[common.TryjobID]*tryjob.Tryjob)
	for _, tj := range failedTryjobs {
		failedTryjobIDs[tj.ID] = tj
	}
	var totalUsedQuota int32
	requiredRetries := make(map[*tryjob.Definition]*tryjob.ExecutionState_Execution)
	for i, exec := range execState.Executions {
		// Only look at the most recent attempt in the execution.
		lastAttempt := exec.Attempts[len(exec.Attempts)-1]
		tj, present := failedTryjobIDs[common.TryjobID(lastAttempt.TryjobId)]
		switch {
		case !present:
			// The attempt is not being updated.
			fallthrough
		case lastAttempt.Status == tj.Status:
			totalUsedQuota += exec.GetUsedQuota()
			// The attempt has already been updated.
			continue
		case present:
			// Update the attempt.
			lastAttempt.Result = tj.Result
			lastAttempt.Status = tj.Status
			if !execState.Requirement.Definitions[i].Critical {
				continue
			}
		}

		runFailingTryjobs = append(runFailingTryjobs, tj)
		requiredRetries[execState.Requirement.Definitions[i]] = exec

		switch {
		case lastAttempt.Reused:
		case tj.Status == tryjob.Status_CANCELLED:
			exec.UsedQuota += execState.GetRequirement().GetRetryConfig().GetTimeoutWeight()
		case tj.Status == tryjob.Status_ENDED && tj.Result.Status == tryjob.Result_FAILED_PERMANENTLY:
			exec.UsedQuota += execState.GetRequirement().GetRetryConfig().GetFailureWeight()
		case tj.Status == tryjob.Status_ENDED && tj.Result.Status == tryjob.Result_FAILED_TRANSIENTLY:
			exec.UsedQuota += execState.GetRequirement().GetRetryConfig().GetTransientFailureWeight()
		default:
			panic(fmt.Errorf("getRetries called with non-failing tryjobs"))
		}

		if tj.Result.GetOutput().GetRetry() == recipe.Output_OUTPUT_RETRY_DENIED {
			logging.Infof(ctx, "tryjob %d cannot be retried as per recipe output", tj.ID)
			execState.Status = tryjob.ExecutionState_FAILED
		}
		if exec.GetUsedQuota() >= execState.GetRequirement().GetRetryConfig().GetSingleQuota() {
			logging.Infof(ctx, "tryjob %d cannot be retried due to insufficient quota", tj.ID)
			execState.Status = tryjob.ExecutionState_FAILED
		}
		totalUsedQuota += exec.GetUsedQuota()
	}
	if totalUsedQuota > execState.GetRequirement().GetRetryConfig().GetGlobalQuota() {
		logging.Infof(ctx, "tryjobs cannot be retried due to insufficient global quota")
		execState.Status = tryjob.ExecutionState_FAILED
	}
	if execState.Status == tryjob.ExecutionState_FAILED {
		return nil
	}
	return requiredRetries
}
