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

package acls

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/run"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
)

const (
	okButDueToOthers     = "CV cannot continue this run due to errors on the other CL(s) included in this run."
	ownerNotCommitter    = "CV cannot trigger the Run for %q because %q is not a committer."
	ownerNotDryRunner    = "CV cannot trigger the Run for %q because %q is not a dry-runner."
	notOwnerNotCommitter = "CV cannot trigger the Run for %q because %q is neither the CL owner nor a committer."
	noLGTM               = "This CL needs to be approved first to trigger a Run."
	untrustedDeps        = "" +
		"CV cannot trigger the Run because the following dependencies require approval.\n" +
		"Unless the triggerer is a committer and the run is for an own CL, " +
		"all the dependencies of which owner is a non-committer must be approved first " +
		"before a DryRun."
)

type decision string

const (
	unused            = "never use" // never use
	yes               = "yes"
	no                = "no"
	needFreshApproval = "need fresh approval"
	needCheckDeps     = "need to check deps"
)

var _ = unused

// CheckResult tells the result of an ACL check performed.
type CheckResult map[*changelist.CL]string

// OK returns true if the result indicates no failures. False, otherwise.
func (res CheckResult) OK() bool {
	return len(res) == 0
}

// Failure returns a failure message for a given RunCL.
//
// Returns an empty string, if the result was ok.
func (res CheckResult) Failure(cl *changelist.CL) string {
	if res.OK() {
		return ""
	}
	msg, ok := res[cl]
	if !ok {
		eids := make([]string, 0, len(res))
		for cl := range res {
			eids = append(eids, cl.ExternalID.MustURL())
		}
		sort.Strings(eids)

		var sb strings.Builder
		sb.WriteString(okButDueToOthers)
		for _, eid := range eids {
			sb.WriteString("\n  - ")
			sb.WriteString(eid)
		}
		return sb.String()
	}
	return msg
}

// FailuresSummary returns a summary of all the failures reported.
//
// Returns an empty string, if the result was ok.
func (res CheckResult) FailuresSummary() string {
	if res.OK() {
		return ""
	}
	msgs := make([]string, 0, len(res))
	for cl, msg := range res {
		msgs = append(msgs, fmt.Sprintf("* %s\n%s", cl.ExternalID.MustURL(), msg))
	}
	sort.Strings(msgs)

	var sb strings.Builder
	sb.WriteString(msgs[0])
	for _, msg := range msgs[1:] {
		sb.WriteString("\n\n")
		sb.WriteString(msg)
	}
	return sb.String()
}

// runCreateChecker holds the evaluation results of a CL Run, and checks
// if the Run can be created.
type runCreateChecker struct {
	cl                      *changelist.CL
	runMode                 run.Mode
	allowOwnerIfSubmittable cfgpb.Verifiers_GerritCQAbility_CQAction

	eval struct {
		owner     identity.Identity
		triggerer identity.Identity

		isApproved           bool // if the CL has been approved (LGTMed) in Gerrit
		isApprovalFresh      bool
		isCommitter          bool // if the triggerer is a committer
		isDryRunner          bool // if the triggerer is a dry runner
		untrustedDeps        []*changelist.CL
		isUntrustedDepsFresh bool
	}
}

func (ck runCreateChecker) checkApproval() (decision, string) {
	if !ck.eval.isApproved {
		// Returns no, even if the snapshot is not fresh.
		// In the following scenario, it's still ok to reject
		// the Run. The triggerer can trigger it again.
		// 1) the run was triggered first w/o an approval,
		// 2) the reviewer approved the CL soon after the trigger.
		return no, noLGTM
	}
	if ck.eval.isApprovalFresh {
		return yes, ""
	}
	return needFreshApproval, ""
}

func (ck runCreateChecker) canTrustDeps() (decision, string) {
	if len(ck.eval.untrustedDeps) == 0 {
		return yes, ""
	}
	if !ck.eval.isUntrustedDepsFresh {
		return needCheckDeps, ""
	}

	var sb strings.Builder
	sb.WriteString(untrustedDeps)
	for _, dep := range ck.eval.untrustedDeps {
		sb.WriteString("\n  - ")

		if dep.Snapshot == nil {
			// There is no CL entity for the Dep. It's likely that
			// it didn't exist from the beginning, or existed but removed
			// somehow.
			sb.WriteString(fmt.Sprintf("clid://%d", dep.ID))
		} else {
			sb.WriteString(dep.ExternalID.MustURL())
		}
	}
	return no, sb.String()

}

func (ck runCreateChecker) canCreateRun() (decision, string) {
	switch ck.runMode {
	case run.FullRun:
		return ck.canCreateFullRun()
	case run.DryRun, run.QuickDryRun:
		return ck.canCreateDryRun()
	default:
		panic(fmt.Errorf("unknown mode %q", ck.runMode))
	}
}

func (ck runCreateChecker) canCreateFullRun() (decision, string) {
	// A committer can run a full run, as long as the CL has been approved.
	if ck.eval.isCommitter {
		return ck.checkApproval()
	}

	// A non-committer can trigger a full-run,
	// if all of the following conditions are met.
	//
	// 1) triggerer == owner
	// 2) triggerer is a dry-runner OR cg.AllowOwnerIfSubmittable == COMMIT
	// 3) the CL has been approved in Gerrit.
	//
	// That is, a dry-runner can trigger a full-run for own CLs w/ an approval.
	// For more context, crbug.com/692611 and go/cq-after-lgtm.
	if ck.eval.triggerer != ck.eval.owner {
		return no, fmt.Sprintf(notOwnerNotCommitter, ck.eval.triggerer, ck.eval.triggerer)
	}
	if !ck.eval.isDryRunner && ck.allowOwnerIfSubmittable != cfgpb.Verifiers_GerritCQAbility_COMMIT {
		return no, fmt.Sprintf(ownerNotCommitter, ck.eval.triggerer, ck.eval.triggerer)
	}
	return ck.checkApproval()
}

func (ck runCreateChecker) canCreateDryRun() (decision, string) {
	// A committer can trigger a [Quick]DryRun w/o approval for own CLs.
	if ck.eval.isCommitter {
		if ck.eval.triggerer == ck.eval.owner {
			return yes, ""
		}
		// In order for a committer to trigger a dry-run for
		// someone else' CL, all the dependencies, of which owner
		// is not a committer, must be approved in Gerrit.
		return ck.canTrustDeps()
	}

	// A non-committer can trigger a dry-run,
	// if all of the following conditions are met.
	//
	// 1) triggerer == owner
	// 2) triggerer is a dry-runner
	//    OR
	//    cg.AllowOwnerIfSubmittable in [COMMIT, DRY_RUN] AND
	//    the CL has been approved in Gerrit.
	// 3) all the dependencies of which owner is not a committer
	// have beeen approved in Gerrit.
	//
	// Note that AllowOwnerIfSubmittable == COMMIT doesn't allow non-dry-runners
	// to trigger a dry-run for own CLs.
	//
	// For more context, crbug.com/692611 and go/cq-after-lgtm.
	if ck.eval.triggerer != ck.eval.owner {
		return no, fmt.Sprintf(notOwnerNotCommitter, ck.eval.triggerer, ck.eval.triggerer)
	}
	if !ck.eval.isDryRunner {
		switch ck.allowOwnerIfSubmittable {
		case cfgpb.Verifiers_GerritCQAbility_DRY_RUN:
		case cfgpb.Verifiers_GerritCQAbility_COMMIT:
		default:
			return no, fmt.Sprintf(ownerNotDryRunner, ck.eval.triggerer, ck.eval.triggerer)
		}
		if dec, msg := ck.checkApproval(); dec != yes {
			return dec, msg
		}
	}
	return ck.canTrustDeps()
}

// CheckRunCreate verifies that the user(s) who triggered Run are authorized
// to create the Run for the CLs.
func CheckRunCreate(ctx context.Context, cg *prjcfg.ConfigGroup, trs []*run.Trigger, cls []*changelist.CL) (CheckResult, error) {
	res := make(CheckResult, len(cls))

	// first check the CLs w/o fresh approvals.
	cks, err := evaluateCLs(ctx, cg, trs, cls)
	if err != nil {
		return nil, err
	}
	needFresh := make([]*runCreateChecker, 0, len(cks))
	needDeps := make([]*runCreateChecker, 0, len(cks))
	for _, ck := range cks {
		switch dec, msg := ck.canCreateRun(); dec {
		case yes: // good
		case no:
			res[ck.cl] = msg
		case needFreshApproval:
			needFresh = append(needFresh, ck)
		case needCheckDeps:
			needDeps = append(needDeps, ck)
		default:
			panic(fmt.Errorf("unknown decision %q", dec))
		}
	}

	// recheck w/ fresh approvals.
	if err := refreshApprovals(ctx, needFresh); err != nil {
		return nil, err
	}
	for _, ck := range needFresh {
		switch dec, msg := ck.canCreateRun(); dec {
		case yes: // good
		case no:
			res[ck.cl] = msg
		case needFreshApproval:
			panic(errors.New("cv.acls.CheckRunCreate: got needFresh again"))
		case needCheckDeps:
			needDeps = append(needDeps, ck)
		default:
			panic(fmt.Errorf("unknown decision %q", dec))
		}
	}

	// final check for untrusted deps.
	if err := evaluateDeps(ctx, cg, needDeps); err != nil {
		return nil, err
	}
	for _, ck := range needDeps {
		switch dec, msg := ck.canCreateRun(); dec {
		case yes: // good
		default:
			res[ck.cl] = msg
		}
	}
	return res, nil
}

func evaluateCLs(ctx context.Context, cg *prjcfg.ConfigGroup, trs []*run.Trigger, cls []*changelist.CL) ([]*runCreateChecker, error) {
	gVerifier := cg.Content.Verifiers.GetGerritCqAbility()
	commGroups := gVerifier.GetCommitterList()
	dryGroups := gVerifier.GetDryRunAccessList()

	var err error
	cks := make([]*runCreateChecker, len(cls))
	triggeredCLs := make(map[common.CLID]struct{}, len(cls))
	for i, cl := range cls {
		tr := trs[i]
		ck := &runCreateChecker{
			cl:                      cl,
			runMode:                 run.Mode(tr.Mode),
			allowOwnerIfSubmittable: gVerifier.GetAllowOwnerIfSubmittable(),
		}

		ck.eval.triggerer, err = identity.MakeIdentity("user:" + tr.Email)
		if err != nil {
			return nil, errors.Annotate(err, "CL(%d): triggerer %q", cl.ID, tr.Email).Err()
		}
		if len(commGroups) > 0 {
			if ck.eval.isCommitter, err = auth.GetState(ctx).DB().IsMember(ctx, ck.eval.triggerer, commGroups); err != nil {
				return nil, errors.Annotate(err, "CL(%d)", cl.ID).Err()
			}
		}
		if len(dryGroups) > 0 {
			if ck.eval.isDryRunner, err = auth.GetState(ctx).DB().IsMember(ctx, ck.eval.triggerer, dryGroups); err != nil {
				return nil, errors.Annotate(err, "CL(%d)", cl.ID).Err()
			}
		}
		if ck.eval.owner, err = cl.Snapshot.OwnerIdentity(); err != nil {
			return nil, errors.Annotate(err, "CL(%d)", cl.ID).Err()
		}
		if ck.eval.isApproved, err = cl.Snapshot.IsSubmittable(); err != nil {
			return nil, errors.Annotate(err, "CL(%d)", cl.ID).Err()
		}
		cks[i] = ck
		triggeredCLs[cls[i].ID] = struct{}{}
	}

	// Find possibly untrusted deps.
	for _, ck := range cks {
		for _, d := range ck.cl.Snapshot.Deps {
			// Deps that are included in the same Run are considered
			// to be trustable.
			did := common.CLID(d.Clid)
			if _, ok := triggeredCLs[did]; ok {
				continue
			}
			ck.eval.untrustedDeps = append(ck.eval.untrustedDeps, &changelist.CL{ID: did})
		}
	}
	return cks, nil
}

func refreshApprovals(ctx context.Context, cks []*runCreateChecker) error {
	freshCLs := make(map[common.CLID]*changelist.CL, len(cks))
	for _, ck := range cks {
		freshCLs[ck.cl.ID] = &changelist.CL{ID: ck.cl.ID}
	}
	_, err := changelist.LoadCLsMap(ctx, freshCLs)
	switch {
	case err == nil:
	case transient.Tag.In(err):
		return err
	default:
		// This is the case where some or all of the CL entities
		// no longer exists. It's safe to assume them as unapproved.
		logging.Warningf(ctx, "Failed in fetching the latest CL snapshots; assuming unapproved: %s", err)
	}

	for i := 0; i < len(cks); i++ {
		snap := freshCLs[cks[i].cl.ID].Snapshot
		if snap == nil {
			// This is the case where the CL entity was missing.
			cks[i].eval.isApproved = false
			cks[i].eval.isApprovalFresh = true
			continue
		}
		isApproved, err := snap.IsSubmittable()
		if err != nil {
			return err
		}
		cks[i].eval.isApproved = isApproved
		cks[i].eval.isApprovalFresh = true
	}
	return nil
}

func evaluateDeps(ctx context.Context, cg *prjcfg.ConfigGroup, cks []*runCreateChecker) error {
	deps := make(map[common.CLID]*changelist.CL)
	for _, ck := range cks {
		for _, d := range ck.eval.untrustedDeps {
			deps[d.ID] = d
		}
	}

	if len(deps) > 0 {
		_, err := changelist.LoadCLsMap(ctx, deps)
		switch {
		case err == nil:
		case transient.Tag.In(err):
			return err
		default:
			// This is where some or all of the CL entities no longer exists.
			// It's safe to assume that the CL is not approved.
			logging.Warningf(ctx, "Failed to fetch the latest CL snapshots for dependencies; assuming unapproved: %s", err)
		}
	}

	commGroups := cg.Content.Verifiers.GetGerritCqAbility().GetCommitterList()
	for _, ck := range cks {
		// filter out trustable deps
		var untrustedDeps []*changelist.CL
		for _, d := range ck.eval.untrustedDeps {
			snap := deps[d.ID].Snapshot
			if snap == nil {
				// this happens if the CL entity didn't exists.
				untrustedDeps = append(untrustedDeps, d)
				continue
			}

			// If a dep is trustable, set the slot in untrustedDeps w/ nil.
			//
			// Dep is trusted, if
			// - it has been approved in Gerrit, OR
			// - the owner is a committer
			switch isApproved, err := snap.IsSubmittable(); {
			case err != nil:
				return err
			case isApproved: // good
			case len(commGroups) == 0:
				untrustedDeps = append(untrustedDeps, d)
			default:
				depOwner, err := snap.OwnerIdentity()
				if err != nil {
					return err
				}
				switch isCommitter, err := auth.GetState(ctx).DB().IsMember(ctx, depOwner, commGroups); {
				case err != nil:
					return err
				case isCommitter: // good
				default:
					untrustedDeps = append(untrustedDeps, d)
				}
			}
		}
		ck.eval.isUntrustedDepsFresh = true
		ck.eval.untrustedDeps = untrustedDeps
	}
	return nil
}
