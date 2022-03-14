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
		"If the Run triggerer is the CL owner and a committer, the deps of the CL are trusted.\n" +
		"Otherwise, all the deps of which owner is not a committer must be approved first before " +
		"a DryRun."
)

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
	commGroups              []string // committer groups
	dryGroups               []string // dry-runner groups

	owner         identity.Identity // the CL owner
	triggerer     identity.Identity // who Run triggerer
	isApproved    bool              // if the CL has been approved (LGTMed) in Gerrit
	untrustedDeps map[common.CLID]*changelist.CL
}

type evalResult struct {
	ok  bool
	msg string
	err error
}

var yes = evalResult{ok: true}

func no(msg string) evalResult {
	return evalResult{msg: msg}
}

func fail(err error) evalResult {
	return evalResult{err: err}
}

func (ck runCreateChecker) canTrustDeps(ctx context.Context, trustedDeps common.CLIDsSet) evalResult {
	uDeps := ck.untrustedDeps
	if len(uDeps) == 0 {
		return yes
	}
	for id := range uDeps {
		if trustedDeps.Has(id) {
			delete(uDeps, id)
		}
	}
	if len(uDeps) == 0 {
		return yes
	}

	// fetch the CL entitiy of the deps and examine if they are trustable.
	// CV never removes CL entities. Hence, this doesn't handle transient and
	// datastore.ErrNoSuchEntity differently.
	if _, err := changelist.LoadCLsMap(ctx, uDeps); err != nil {
		return fail(err)
	}
	for id, d := range uDeps {
		// Dep is trusted, if
		// - it has been approved in Gerrit, OR
		// - the owner is a committer
		switch isApproved, err := d.Snapshot.IsSubmittable(); {
		case err != nil:
			return fail(errors.Annotate(err, "dep-CL(%d)", id).Err())
		case isApproved:
			trustedDeps.Add(id)
			delete(uDeps, id)
			continue
		}

		depOwner, err := d.Snapshot.OwnerIdentity()
		if err != nil {
			return fail(errors.Annotate(err, "dep-CL(%d)", id).Err())
		}
		switch isCommitter, err := ck.isCommitter(ctx, depOwner); {
		case err != nil:
			return fail(errors.Annotate(err,
				"dep-CL(%d): checking if owner %q is a committer", id, depOwner).Err())
		case isCommitter:
			trustedDeps.Add(id)
			delete(uDeps, id)
			continue
		}
	}
	if len(uDeps) == 0 {
		return yes
	}

	var sb strings.Builder
	sb.WriteString(untrustedDeps)
	for _, d := range uDeps {
		sb.WriteString("\n  - ")
		sb.WriteString(d.ExternalID.MustURL())
	}
	return no(sb.String())
}

func (ck runCreateChecker) canCreateRun(ctx context.Context, trustedDeps common.CLIDsSet) evalResult {
	switch ck.runMode {
	case run.FullRun:
		return ck.canCreateFullRun(ctx)
	case run.DryRun, run.QuickDryRun:
		return ck.canCreateDryRun(ctx, trustedDeps)
	default:
		panic(fmt.Errorf("unknown mode %q", ck.runMode))
	}
}

func (ck runCreateChecker) canCreateFullRun(ctx context.Context) evalResult {
	// A committer can run a full run, as long as the CL has been approved.
	isCommitter, err := ck.isCommitter(ctx, ck.triggerer)
	if err != nil {
		return fail(err)
	}
	if isCommitter {
		if ck.isApproved {
			return yes
		}
		return no(noLGTM)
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
		return no(fmt.Sprintf(notOwnerNotCommitter, ck.triggerer, ck.triggerer))
	}
	isDryRunner, err := ck.isDryRunner(ctx, ck.triggerer)
	if err != nil {
		return fail(err)
	}
	if !isDryRunner && ck.allowOwnerIfSubmittable != cfgpb.Verifiers_GerritCQAbility_COMMIT {
		return no(fmt.Sprintf(ownerNotCommitter, ck.triggerer, ck.triggerer))
	}
	if !ck.isApproved {
		return no(noLGTM)
	}
	return yes
}

func (ck runCreateChecker) canCreateDryRun(ctx context.Context, trustedDeps common.CLIDsSet) evalResult {
	// A committer can trigger a [Quick]DryRun w/o approval for own CLs.
	isCommitter, err := ck.isCommitter(ctx, ck.triggerer)
	if err != nil {
		return fail(err)
	}
	if isCommitter {
		if ck.triggerer == ck.owner {
			return yes
		}
		// In order for a committer to trigger a dry-run for
		// someone else' CL, all the dependencies, of which owner
		// is not a committer, must be approved in Gerrit.
		return ck.canTrustDeps(ctx, trustedDeps)
	}

	// A non-committer can trigger a dry-run,
	// if all of the following conditions are met.
	//
	// 1) triggerer == owner
	// 2) triggerer is a dry-runner
	//    OR
	//    cg.AllowOwnerIfSubmittable in [COMMIT, DRY_RUN] AND
	//		the CL has been approved in Gerrit.
	// 3) all the deps are trusted.
	//
	// A dep is trusted, if at least one of the following conditions is met.
	// - the dep is one of the CLs included in the Run
	// - the owner of the dep is a committer
	// - the dep has been approved in Gerrit
	//
	// Note that AllowOwnerIfSubmittable == COMMIT doesn't allow non-dry-runners
	// to trigger a dry-run for own CLs.
	//
	// For more context, crbug.com/692611 and go/cq-after-lgtm.
	if ck.triggerer != ck.owner {
		return no(fmt.Sprintf(notOwnerNotCommitter, ck.triggerer, ck.triggerer))
	}
	isDryRunner, err := ck.isDryRunner(ctx, ck.triggerer)
	if err != nil {
		return fail(err)
	}
	if !isDryRunner {
		switch ck.allowOwnerIfSubmittable {
		case cfgpb.Verifiers_GerritCQAbility_DRY_RUN:
		case cfgpb.Verifiers_GerritCQAbility_COMMIT:
		default:
			return no(fmt.Sprintf(ownerNotDryRunner, ck.triggerer, ck.triggerer))
		}
		if !ck.isApproved {
			return no(noLGTM)
		}
		return ck.canTrustDeps(ctx, trustedDeps)
	}
	return yes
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
	cks, trustedDeps, err := evaluateCLs(ctx, cg, trs, cls)
	if err != nil {
		return nil, err
	}
	for _, ck := range cks {
		switch dec := ck.canCreateRun(ctx, trustedDeps); {
		case dec.err != nil:
			return nil, err
		case dec.ok:
		case !dec.ok:
			res[ck.cl] = dec.msg
		}
	}
	return res, nil
}

func evaluateCLs(ctx context.Context, cg *prjcfg.ConfigGroup, trs []*run.Trigger, cls []*changelist.CL) ([]*runCreateChecker, common.CLIDsSet, error) {
	gVerifier := cg.Content.Verifiers.GetGerritCqAbility()

	var untrustedDeps map[common.CLID]*changelist.CL
	cks := make([]*runCreateChecker, len(cls))
	trustedDeps := make(common.CLIDsSet, len(cls))
	for i, cl := range cls {
		tr := trs[i]
		triggerer, err := identity.MakeIdentity("user:" + tr.Email)
		if err != nil {
			return nil, nil, errors.Annotate(err, "CL(%d): triggerer %q", cl.ID, tr.Email).Err()
		}
		owner, err := cl.Snapshot.OwnerIdentity()
		if err != nil {
			return nil, nil, errors.Annotate(err, "CL(%d)", cl.ID).Err()
		}
		isApproved, err := cl.Snapshot.IsSubmittable()
		if err != nil {
			return nil, nil, errors.Annotate(err, "CL(%d)", cl.ID).Err()
		}
		// by default, all deps are untrusted.
		if len(cl.Snapshot.Deps) > 0 {
			untrustedDeps = make(map[common.CLID]*changelist.CL, len(cl.Snapshot.Deps))
			for _, d := range cl.Snapshot.Deps {
				untrustedDeps[common.CLID(d.Clid)] = &changelist.CL{ID: common.CLID(d.Clid)}
			}
		}
		cks[i] = &runCreateChecker{
			cl:                      cl,
			runMode:                 run.Mode(tr.Mode),
			allowOwnerIfSubmittable: gVerifier.GetAllowOwnerIfSubmittable(),
			commGroups:              gVerifier.GetCommitterList(),
			dryGroups:               gVerifier.GetDryRunAccessList(),

			owner:         owner,
			triggerer:     triggerer,
			isApproved:    isApproved,
			untrustedDeps: untrustedDeps,
		}

		// the CLs included in the Run can be trustable deps for each other.
		trustedDeps.Add(cl.ID)
	}
	return cks, trustedDeps, nil
}
