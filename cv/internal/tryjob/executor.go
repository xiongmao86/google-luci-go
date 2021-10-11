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

	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
)

// CLPatchSet identifies a Patchset in a CL.
//
// It is formatted as "${CLID}/${Patchset_Number}" where CLID is the internal
// common.CLID of the CL.
type CLPatchSet string

// TryjobsExecutor tracks the execution of Tryjobs to verify a Run.
type TryjobsExecutor struct {
	_kind  string                `gae:"$kind,TryjobExecutor"`
	_extra datastore.PropertyMap `gae:"-,extra"`

	// ID is always 1 as there should be exactly one such entity existing per run.
	ID  int64          `gae:"$id,1"`
	Run *datastore.Key `gae:"$parent"`
	// Active indicates whether this executor is still active.
	//
	// Executor is active if the associated Run is RUNNING. If no longer active,
	// the executor will only update the tracking state and cancel Tryjobs
	// if needed. No new Tryjob will be launched even if the owner gain the ACL
	// to a Tryjob.
	Active bool `gae:",noindex"`
	// ConfigGroupID is the ID of the ConfigGroup that is used by this Executor.
	ConfigGroupID prjcfg.ConfigGroupID `gae:",noindex"`
	// CLPatchSets are all (CL, PS) in this Run and will be referenced by Tryjobs.
	//
	// Sorted and Indexed.
	CLPatchSets CLPatchSet
	// RetryConfig is the retry configuration applied to Tryjobs.
	RetryConfig *cfgpb.Verifiers_Tryjob_RetryConfig
	// State is the state of all Tryjobs execution.
	State *ExecutionState
}

type ExecutorRunner struct {
	// Enabled indicates whether this tryjob executor should actually run.
	// This will be removed after TE is fully implemented and replaces CQD's
	// tryjob triggering.
	Enabled bool
	// Add fields here that know how to trigger jobs and search buildbucket for reusable jobs.
	// e.g. buildbucketClient
}

// Run loads a TryjobsExecutor from datastore and resumes its operation.
func (er *ExecutorRunner) Run(ctx context.Context, rID common.RunID, purpose string) error {
	parent := datastore.NewKey(ctx, "Run", string(rID), 0, nil)
	te := &TryjobsExecutor{Run: parent, ID: 1}
	err := datastore.Get(ctx, te)
	if err != nil {
		return err
	}
	logging.Debugf(ctx, "Loaded TryjobsExecutor for run %s", rID)
	if er.Enabled {
		//	 changes = te.Continue()
		//   if changes{
		//       datastore.Put(te)
		//   }
		// }
		//
		// if purpose == newRun && te.active: schedule a new task in 5 minutes
		// This is unimplemented.
		// Drop the datastore entity as it isn't used currently.
		return nil
	} else {
		return datastore.Delete(ctx, te)
	}
}

const RunTryjobExecutorTaskClass = "run-tryjob-executor"
const TryjobExecutorQueue = "run-tryjob-executor"

func NewExecutorRunner(tqd *tq.Dispatcher) *ExecutorRunner {
	er := &ExecutorRunner{}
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
			return common.TQifyError(ctx, er.Run(ctx, rID, task.Purpose))
		},
	})
	return er
}
