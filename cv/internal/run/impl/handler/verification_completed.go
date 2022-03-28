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

package handler

import (
	"context"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/migration"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/impl/state"
)

const (
	logEntryCQDVerifiedLabel      = "CQD Verified"
	logEntryCQDVerificationFailed = "CQD Verification Failed"
)

// OnCQDVerificationCompleted implements Handler interface.
func (impl *Impl) OnCQDVerificationCompleted(ctx context.Context, rs *state.RunState) (*Result, error) {
	switch status := rs.Status; {
	case run.IsEnded(status):
		logging.Debugf(ctx, "Ignoring CQDVerificationCompleted event because Run is %s", status)
		return &Result{State: rs}, nil
	case status == run.Status_WAITING_FOR_SUBMISSION || status == run.Status_SUBMITTING:
		// Run probably entered submission phase due to previously received
		// CQDVerificationCompleted event. Delay processing this event
		// until submission completes.
		return &Result{State: rs, PreserveEvents: true}, nil
	case status != run.Status_RUNNING:
		return nil, errors.Reason("expected RUNNING status, got %s", status).Err()
	}

	vr := migration.VerifiedCQDRun{ID: rs.ID}
	switch err := datastore.Get(ctx, &vr); {
	case err == datastore.ErrNoSuchEntity:
		return nil, errors.New("received CQDVerificationCompleted event but VerifiedRun entity doesn't exist")
	case err != nil:
		return nil, errors.Annotate(err, "failed to load VerifiedRun").Tag(transient.Tag).Err()
	}

	// TODO(crbug/1268574): Delete after we are confident that CV and CQ make
	// the same decision.
	compareRunCreationResult(ctx, rs, vr.Payload.GetFailedVerifier())
	return &Result{State: rs}, nil
}

func (impl *Impl) cancelTriggers(ctx context.Context, rs *state.RunState, meta reviewInputMeta) error {
	runCLs, err := run.LoadRunCLs(ctx, rs.ID, rs.CLs)
	if err != nil {
		return err
	}
	runCLExternalIDs := make([]changelist.ExternalID, len(runCLs))
	for i, cl := range runCLs {
		runCLExternalIDs[i] = cl.ExternalID
	}
	cg, err := prjcfg.GetConfigGroup(ctx, rs.ID.LUCIProject(), rs.ConfigGroupID)
	if err != nil {
		return err
	}
	return impl.cancelCLTriggers(ctx, rs.ID, runCLs, runCLExternalIDs, cg, meta)
}

func compareRunCreationResult(ctx context.Context, rs *state.RunState, cqdFailedVerifier string) {
	if rs.CreationAllowed == run.CreationAllowedUnset {
		logging.Warningf(ctx, "crbug/1268574 - %s: CreationAllowed was unset.", rs.ID)
		return
	}
	cqAllowed := cqdFailedVerifier != "gerrit_cq_ability"
	cvAllowed := rs.CreationAllowed == run.CreationAllowedYes
	switch {
	case cvAllowed && cqAllowed:
		logging.Debugf(ctx, "crbug/1268574 - %s: Both CV and CQDaemon allowed run creation", rs.ID)
	case cvAllowed && !cqAllowed:
		logging.Warningf(ctx, "crbug/1268574 - %s: CV allowed creation but CQ didn't. Triggering time: %s all CLs: %v", rs.ID, rs.CreateTime, rs.CLs)
	case !cvAllowed && !cqAllowed:
		logging.Debugf(ctx, "crbug/1268574 - %s: Both CV and CQDaemon denied run creation", rs.ID)
	case !cvAllowed && cqAllowed:
		logging.Warningf(ctx, "crbug/1268574 - %s: CV denied creation but CQ allowed. Triggering time: %s. All CLs: %v", rs.ID, rs.CreateTime, rs.CLs)
	}
}
