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
	"strings"

	"google.golang.org/protobuf/encoding/protojson"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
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
	suspiciousNoLGTM     = noLGTM +
		"That said, the CL appears to satisfy all the submit requirements, " +
		"even though Gerrit reports that the CL is not submittable. " +
		"It's possible that your project and/or CV could be misconfigured. " +
		"Please contact your project's infra team."
	untrustedDeps = "" +
		"CV cannot trigger the Run because of the following dependencies. " +
		"They must be approved because their owners are not committers. " +
		"Alternatively, you can ask the owner of this CL to trigger a dry-run."
	untrustedDepsAllSuspicious = "" +
		"That said, all they appear to satisfy all the submit requirements. " +
		"It's possible that your project and/or CV could be misconfigured. " +
		"Please contact your project's infra team."
	untrustedDepsSomeSuspicious = "" +
		"That said, the following CLs appear to satisfy all the submit requirements. " +
		"It's possible that your project and/or CV could be misconfigured. " +
		"Please contact your project's infra team."
)

// runCreateChecker holds the evaluation results of a CL Run, and checks
// if the Run can be created.
type runCreateChecker struct {
	cl                      *changelist.CL
	runMode                 run.Mode
	allowOwnerIfSubmittable cfgpb.Verifiers_GerritCQAbility_CQAction
	commGroups              []string // committer groups
	dryGroups               []string // dry-runner groups

	owner                    identity.Identity // the CL owner
	triggerer                identity.Identity // the Run triggerer
	isApproved               bool              // if the CL has been approved (LGTMed) in Gerrit
	isSuspiciouslyUnapproved bool              // true if isApproved == false w/ all submit reqs met
	depsToExamine            common.CLIDs      // deps that are possibly untrusted.
	trustedDeps              common.CLIDsSet   // deps that have been proven to be trustable.
}

func (ck runCreateChecker) canTrustDeps(ctx context.Context) (evalResult, error) {
	if len(ck.depsToExamine) == 0 {
		return yes, nil
	}
	deps := make([]*changelist.CL, 0, len(ck.depsToExamine))
	for _, id := range ck.depsToExamine {
		if !ck.trustedDeps.Has(id) {
			deps = append(deps, &changelist.CL{ID: id})
		}
	}
	if len(deps) == 0 {
		return yes, nil
	}

	// Fetch the CL entity of the deps and examine if they are trustable.
	// CV never removes CL entities. Hence, this handles transient and
	// datastore.ErrNoSuchEntity in the same way.
	if err := changelist.LoadCLs(ctx, deps); err != nil {
		return no, err
	}
	var shouldHaveBeenTrusted []*changelist.CL
	untrusted := deps[:0]
	for _, d := range deps {
		// Dep is trusted, if
		// - it has been approved in Gerrit, OR
		// - the owner is a committer
		switch isApproved, err := checkApproval(d.Snapshot); {
		case err != nil:
			return no, errors.Annotate(err, "dep-CL(%d)", d.ID).Err()
		case isApproved:
			ck.trustedDeps.Add(d.ID)
			continue
		}

		depOwner, err := d.Snapshot.OwnerIdentity()
		if err != nil {
			return no, errors.Annotate(err, "dep-CL(%d)", d.ID).Err()
		}
		switch isCommitter, err := ck.isCommitter(ctx, depOwner); {
		case err != nil:
			return no, errors.Annotate(err,
				"dep-CL(%d): checking if owner %q is a committer", d.ID, depOwner).Err()
		case isCommitter:
			ck.trustedDeps.Add(d.ID)
			continue
		}
		// It's possible that a CL is marked as not submittable, although all the submit
		// requirements are met. It's likely a bug in the project config.
		//
		// Note that this does NOT include the not-approved CLs from committers.
		// It's possible that they could also be marked as not-approved while satisfying
		// all the requirements.
		if len(d.Snapshot.GetGerrit().GetInfo().GetSubmitRequirements()) > 0 {
			if checkSubmitRequirements(ctx, d.Snapshot) {
				reportSuspiciouslyUnapproved(ctx, d, true)
				//shouldHaveBeenTrusted = append(shouldHaveBeenTrusted, d)
			}
		}
		untrusted = append(untrusted, d)
	}
	if len(untrusted) == 0 {
		return yes, nil
	}

	var sb strings.Builder
	sb.WriteString(untrustedDeps)
	for _, d := range untrusted {
		sb.WriteString("\n  - ")
		sb.WriteString(d.ExternalID.MustURL())
	}
	switch {
	// are all untrusted deps suspicious?
	case len(untrusted) == len(shouldHaveBeenTrusted) &&
		untrusted[0] == shouldHaveBeenTrusted[0] &&
		untrusted[len(untrusted)-1] == shouldHaveBeenTrusted[len(shouldHaveBeenTrusted)-1]:
		sb.WriteString("\n\n")
		sb.WriteString(untrustedDepsAllSuspicious)
	case len(shouldHaveBeenTrusted) > 0:
		sb.WriteString("\n\n")
		sb.WriteString(untrustedDepsSomeSuspicious)
		for _, d := range shouldHaveBeenTrusted {
			sb.WriteString("\n - ")
			sb.WriteString(d.ExternalID.MustURL())
		}
	}

	return noWithReason(sb.String()), nil
}

func (ck runCreateChecker) canCreateRun(ctx context.Context) (evalResult, error) {
	switch ck.runMode {
	case run.FullRun:
		return ck.canCreateFullRun(ctx)
	case run.DryRun, run.QuickDryRun:
		return ck.canCreateDryRun(ctx)
	default:
		panic(fmt.Errorf("unknown mode %q", ck.runMode))
	}
}

func (ck runCreateChecker) canCreateFullRun(ctx context.Context) (evalResult, error) {
	// A committer can run a full run, as long as the CL has been approved.
	isCommitter, err := ck.isCommitter(ctx, ck.triggerer)
	if err != nil {
		return no, err
	}
	if isCommitter {
		switch {
		case ck.isApproved:
			return yes, nil
		case ck.isSuspiciouslyUnapproved:
			reportSuspiciouslyUnapproved(ctx, ck.cl, false)
			//return noWithReason(suspiciousNoLGTM), nil
		}
		return noWithReason(noLGTM), nil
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
	if ck.triggerer != ck.owner {
		return noWithReason(fmt.Sprintf(notOwnerNotCommitter, ck.triggerer, ck.triggerer)), nil
	}
	isDryRunner, err := ck.isDryRunner(ctx, ck.triggerer)
	if err != nil {
		return no, err
	}
	if !isDryRunner && ck.allowOwnerIfSubmittable != cfgpb.Verifiers_GerritCQAbility_COMMIT {
		return noWithReason(fmt.Sprintf(ownerNotCommitter, ck.triggerer, ck.triggerer)), nil
	}
	if !ck.isApproved {
		if ck.isSuspiciouslyUnapproved {
			reportSuspiciouslyUnapproved(ctx, ck.cl, false)
			//return noWithReason(suspiciousNoLGTM), nil
		}
		return noWithReason(noLGTM), nil
	}
	return yes, nil
}

func (ck runCreateChecker) canCreateDryRun(ctx context.Context) (evalResult, error) {
	// A committer can trigger a [Quick]DryRun w/o approval for own CLs.
	isCommitter, err := ck.isCommitter(ctx, ck.triggerer)
	if err != nil {
		return no, err
	}
	if isCommitter {
		if ck.triggerer == ck.owner {
			return yes, nil
		}
		// In order for a committer to trigger a dry-run for
		// someone else' CL, all the dependencies, of which owner
		// is not a committer, must be approved in Gerrit.
		return ck.canTrustDeps(ctx)
	}

	// A non-committer can trigger a dry-run,
	// if all of the following conditions are met.
	//
	// 1) triggerer == owner
	// 2) triggerer is a dry-runner
	//    OR
	//    cg.AllowOwnerIfSubmittable in [COMMIT, DRY_RUN] AND
	//      the CL has been approved in Gerrit.
	// 3) all the deps are trusted.
	//
	// A dep is trusted, if at least one of the following conditions are met.
	// - the dep is one of the CLs included in the Run
	// - the owner of the dep is a committer
	// - the dep has been approved in Gerrit
	//
	// For more context, crbug.com/692611 and go/cq-after-lgtm.
	if ck.triggerer != ck.owner {
		return noWithReason(fmt.Sprintf(notOwnerNotCommitter, ck.triggerer, ck.triggerer)), nil
	}
	isDryRunner, err := ck.isDryRunner(ctx, ck.triggerer)
	if err != nil {
		return no, err
	}
	if !isDryRunner {
		switch ck.allowOwnerIfSubmittable {
		case cfgpb.Verifiers_GerritCQAbility_DRY_RUN:
		case cfgpb.Verifiers_GerritCQAbility_COMMIT:
		default:
			return noWithReason(fmt.Sprintf(ownerNotDryRunner, ck.triggerer, ck.triggerer)), nil
		}
		if !ck.isApproved {
			if ck.isSuspiciouslyUnapproved {
				reportSuspiciouslyUnapproved(ctx, ck.cl, false)
				//return noWithReason(suspiciousNoLGTM), nil
			}
			return noWithReason(noLGTM), nil
		}
		return ck.canTrustDeps(ctx)
	}
	return yes, nil
}

func (ck runCreateChecker) isDryRunner(ctx context.Context, id identity.Identity) (bool, error) {
	if len(ck.dryGroups) == 0 {
		return false, nil
	}
	return auth.GetState(ctx).DB().IsMember(ctx, id, ck.dryGroups)
}

func (ck runCreateChecker) isCommitter(ctx context.Context, id identity.Identity) (bool, error) {
	if len(ck.commGroups) == 0 {
		return false, nil
	}
	return auth.GetState(ctx).DB().IsMember(ctx, id, ck.commGroups)
}

// CheckRunCreate verifies that the user(s) who triggered Run are authorized
// to create the Run for the CLs.
func CheckRunCreate(ctx context.Context, cg *prjcfg.ConfigGroup, trs []*run.Trigger, cls []*changelist.CL) (CheckResult, error) {
	res := make(CheckResult, len(cls))
	cks, err := evaluateCLs(ctx, cg, trs, cls)
	if err != nil {
		return nil, err
	}
	for _, ck := range cks {
		switch result, err := ck.canCreateRun(ctx); {
		case err != nil:
			return nil, err
		case !result.ok:
			res[ck.cl] = result.reason
		}
	}
	return res, nil
}

func checkApproval(snap *changelist.Snapshot) (bool, error) {
	switch isSubmitted, err := snap.IsSubmitted(); {
	case err != nil:
		return false, err
	case isSubmitted:
		return true, nil
	}
	isSubmittable, err := snap.IsSubmittable()
	if err != nil {
		return false, err
	}
	return isSubmittable, nil
}

func evaluateCLs(ctx context.Context, cg *prjcfg.ConfigGroup, trs []*run.Trigger, cls []*changelist.CL) ([]*runCreateChecker, error) {
	gVerifier := cg.Content.Verifiers.GetGerritCqAbility()

	cks := make([]*runCreateChecker, len(cls))
	trustedDeps := make(common.CLIDsSet, len(cls))
	for i, cl := range cls {
		tr := trs[i]
		triggerer, err := identity.MakeIdentity("user:" + tr.Email)
		if err != nil {
			return nil, errors.Annotate(err, "CL(%d): triggerer %q", cl.ID, tr.Email).Err()
		}
		owner, err := cl.Snapshot.OwnerIdentity()
		if err != nil {
			return nil, errors.Annotate(err, "CL(%d)", cl.ID).Err()
		}
		isApproved, err := checkApproval(cl.Snapshot)
		if err != nil {
			return nil, errors.Annotate(err, "CL(%d)", cl.ID).Err()
		}
		// by default, all deps are untrusted, unless they are part of the Run.
		var depsToExamine common.CLIDs
		if len(cl.Snapshot.Deps) > 0 {
			depsToExamine = make(common.CLIDs, len(cl.Snapshot.Deps))
			for i, d := range cl.Snapshot.Deps {
				depsToExamine[i] = common.CLID(d.Clid)
			}
		}
		trustedDeps.Add(cl.ID)
		cks[i] = &runCreateChecker{
			cl:                      cl,
			runMode:                 run.Mode(tr.Mode),
			allowOwnerIfSubmittable: gVerifier.GetAllowOwnerIfSubmittable(),
			commGroups:              gVerifier.GetCommitterList(),
			dryGroups:               gVerifier.GetDryRunAccessList(),

			owner:         owner,
			triggerer:     triggerer,
			isApproved:    isApproved,
			depsToExamine: depsToExamine,
			trustedDeps:   trustedDeps,

			isSuspiciouslyUnapproved: !isApproved &&
				len(cl.Snapshot.GetGerrit().GetInfo().GetSubmitRequirements()) > 0 &&
				checkSubmitRequirements(ctx, cl.Snapshot),
		}
	}
	return cks, nil
}

// checkSubmitRequirements returns true if all the applicable requirements were satisfied.
func checkSubmitRequirements(ctx context.Context, snap *changelist.Snapshot) bool {
	// if the snapshot is missing submit_requirements, it's probably that the project config
	// hasn't been updated to use the submit requirements.
	for _, req := range snap.GetGerrit().GetInfo().GetSubmitRequirements() {
		switch req.GetStatus() {
		// These are a list of the statuses that are considered to be satisfied.
		case gerritpb.SubmitRequirementResultInfo_NOT_APPLICABLE:
		case gerritpb.SubmitRequirementResultInfo_SATISFIED:
		case gerritpb.SubmitRequirementResultInfo_OVERRIDDEN:
		case gerritpb.SubmitRequirementResultInfo_FORCED:

		// Log the error. It may be helpful for diagnosing the reason of a Run rejection.
		case gerritpb.SubmitRequirementResultInfo_ERROR:
			logging.Warningf(ctx, "Gerrit reported SubmissionRequirement error %s",
				protojson.MarshalOptions{}.Format(req))
			return false
		default:
			return false
		}
	}
	// Gerrit UI doesn't list the submit requirements with NOT_APPLICABLE, and it's possible
	// that all the submit requirements were NOT_APPLICABLE for a given CL.
	//
	// If so, it'd be confusing if
	// - Gerrit reports that the CL is not submittable, and
	// - CV posts a Run rejection message, alerting that the CL is not submittable although
	// all the submit requirements are met. (but the Gerrit UI wouldn't show any requirements)
	//
	// Neverthless, this still returns true to give the possibly-confusing message to the user.
	// The CL should have been marked as submittable, if all the requirements were NOT_APPLICABLE.
	// The Gerrit UI alone is already confusing the user, if the CL is not submittable but the UI
	// doesn't show why. It's better to investigate and fix the project config.
	//
	// If the CL was marked as submittable, the possibly-confusing message wouldn't be posted.
	return true
}

func reportSuspiciouslyUnapproved(ctx context.Context, cl *changelist.CL, isDep bool) {
	var b strings.Builder
	target := "CL"
	if isDep {
		target = "dep-CL"
	}
	fmt.Fprintf(&b, "crbug/1300301: %s(%d) is not submittable, ", target, cl.ID)
	fmt.Fprintf(&b, "while satisfying all the submit requirements - [")
	for i, req := range cl.Snapshot.GetGerrit().GetInfo().GetSubmitRequirements() {
		comma := ""
		if i > 0 {
			comma = ", "
		}
		fmt.Fprintf(&b, "%s(%s, %s)", comma, req.Name, req.Status.String())
	}
	fmt.Fprintf(&b, "]")
	logging.Errorf(ctx, b.String())
}
