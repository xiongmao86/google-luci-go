// Copyright 2021 The LUCI Authors.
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

package tryjob

import (
	"context"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/experiments"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/common"
)

// ExecutorRunner knows how to how to trigger and monitor tryjobs pertaining to
// Runs.
type ExecutorRunner struct {
	// Enabled indicates whether this tryjob executor should actually run.
	// This will be removed after TE is fully implemented and replaces CQD's
	// tryjob triggering.
	Enabled bool
	// Add fields here that know how to trigger jobs and search buildbucket for reusable jobs.
	// e.g. buildbucketClient
}

func (er *ExecutorRunner) pokeTryjobsExecutor(ctx context.Context, rID common.RunID, selfRecur bool) error {
	if er.Enabled {
		return errors.Reason("Not implemented").Err()
	}
	logging.Debugf(ctx, "TryjobsExecutor for run %s is disabled", rID)
	return nil
}

const RunTryjobExecutorTaskClass = "run-tryjob-executor"
const TryjobExecutorQueue = "run-tryjob-executor"
const ExperimentName = "run-tryjob-executor"

// Register sets up tq handlers related to tryjob execution.
func Register(ctx context.Context, tqd *tq.Dispatcher) {
	enable, ok := experiments.GetByName(ExperimentName)
	er := ExecutorRunner{Enabled: ok && enable.Enabled(ctx)}
	tqd.RegisterTaskClass(tq.TaskClass{
		ID:           RunTryjobExecutorTaskClass,
		Queue:        TryjobExecutorQueue,
		Prototype:    &RunTryjobExecutorTask{},
		Kind:         tq.Transactional,
		Quiet:        true,
		QuietOnError: true,
		Handler: func(ctx context.Context, payload proto.Message) error {
			task := payload.(*RunTryjobExecutorTask)
			rID := common.RunID(task.GetRunId())
			return common.TQifyError(ctx, er.pokeTryjobsExecutor(ctx, rID, task.SelfRecur))
		},
	})
}
