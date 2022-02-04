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

	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/run"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
)

const (
	okButDueToOthers     = "CV cannot continue this run due to errors on the other CL(s) included in this run."
	ownerNotCommitter    = "CV cannot trigger the Run for %q because %q is not a committer."
	notOwnerNotCommitter = "CV cannot trigger the Run for %q because %q is neither the CL owner nor a committer."
	ownerNotDryRunner    = "CV cannot trigger the Run for %q because %q is not a dry-runner."
	noLGTM               = "This CL needs to be approved first to trigger a Run."
)

// CheckResult tells the result of an ACL check performed.
type CheckResult map[*run.RunCL]string

// OK returns true if the result indicates no failures. False, otherwise.
func (res CheckResult) OK() bool {
	return len(res) == 0
}

// Failure returns a failure message for a given RunCL.
//
// Returns an empty string, if the result was ok.
func (res CheckResult) Failure(rcl *run.RunCL) string {
	if res.OK() {
		return ""
	}
	msg, ok := res[rcl]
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
	for cl, reason := range res {
		msgs = append(msgs, fmt.Sprintf("* %s\n%s", cl.ExternalID.MustURL(), reason))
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

type runCLVerifier struct {
	owner     identity.Identity
	triggerer identity.Identity

	isApproved  bool // if the CL has been approved (LGTMed) in Gerrit
	isCommitter bool // if the triggerer is a committer
	isDryRunner bool // if the triggerer is a dry runner

	allowOwnerIfSubmittable cfgpb.Verifiers_GerritCQAbility_CQAction
}

func newRunCLVerifier(ctx context.Context, cg *prjcfg.ConfigGroup, cl *run.RunCL) (runCLVerifier, error) {
	var v runCLVerifier
	var err error
	if v.triggerer, err = identity.MakeIdentity("user:" + cl.Trigger.Email); err != nil {
		return v, errors.Annotate(err, "triggerer %q is invalid identity", cl.Trigger.Email).Err()
	}
	if v.owner, err = cl.Detail.OwnerIdentity(); err != nil {
		return v, errors.Annotate(err, "owner is invalid identity").Err()
	}
	if v.isApproved, err = cl.Detail.IsSubmittable(); err != nil {
		return v, errors.Annotate(err, "checking if CL is submittable").Err()
	}

	gVerifier := cg.Content.Verifiers.GetGerritCqAbility()
	if grps := gVerifier.GetCommitterList(); len(grps) > 0 {
		if v.isCommitter, err = auth.GetState(ctx).DB().IsMember(ctx, v.triggerer, grps); err != nil {
			return v, errors.Annotate(err, "checking if triggerer %q is committer", v.triggerer).Err()
		}
	}
	if grps := gVerifier.GetDryRunAccessList(); len(grps) > 0 {
		if v.isDryRunner, err = auth.GetState(ctx).DB().IsMember(ctx, v.triggerer, grps); err != nil {
			return v, errors.Annotate(err, "checking if triggerer %q is dry-runner", v.owner).Err()
		}
	}
	v.allowOwnerIfSubmittable = gVerifier.GetAllowOwnerIfSubmittable()
	return v, nil
}

func (v runCLVerifier) verifyFullRun() (bool, string) {
	// A committer can run a full run, as long as the CL has been approved.
	if v.isCommitter {
		if v.isApproved {
			return true, ""
		}
		return false, noLGTM
	}

	// A non-committer can trigger a full-run,
	// if all of the following conditions are met.
	//
	// 1) triggerer == owner
	// 2) triggerer is a dry-runner OR cg.AllowOwnerIfSubmittable == COMMIT
	// 3) the CL has been approved in Gerrit.
	//
	// Note that a dry-runner can run a full-run for own CLs that
	// have been approved in Gerrit.
	//
	// For more context, crbug.com/692611 and go/cq-after-lgtm.
	if v.triggerer != v.owner {
		return false, fmt.Sprintf(notOwnerNotCommitter, v.triggerer, v.triggerer)
	}
	if !v.isDryRunner && v.allowOwnerIfSubmittable != cfgpb.Verifiers_GerritCQAbility_COMMIT {
		return false, fmt.Sprintf(ownerNotCommitter, v.triggerer, v.triggerer)
	}
	if !v.isApproved {
		return false, noLGTM
	}
	return true, ""
}

func (v runCLVerifier) verifyDryRun() (bool, string) {
	// A committer can trigger a [Quick]DryRun w/o approval for own CLs.
	if v.isCommitter {
		if v.triggerer == v.owner {
			return true, ""
		}
		// In order for a committer to triggerer a dry-run for
		// someone else' CL, all the depencies, of which owner
		// is not a committer, must be approved in Gerrit.
		//
		// TODO(ddoman): return false if there is an unapproved dependeny
		// of which owner is not a committer.
		return true, ""
	}

	// A non-committer can trigger a dry-run,
	// if all of the following conditions are met.
	//
	// 1) triggerer == owner
	// 2) triggerer is a dry-runner OR
	//	cg.AllowOwnerIfSubmittable is either COMMIT or DRY_RUN.
	// 3) the CL has been approved in Gerrit.
	// 4) all the dependencies of which owner is not a committer
	// have beeen approved in Gerrit.
	//
	// Note that AllowOwnerIfSubmittable == COMMIT doesn't allow non-dry-runners
	// to trigger a dry-run for own CLs.
	//
	// For more context, crbug.com/692611 and go/cq-after-lgtm.
	if v.triggerer != v.owner {
		return false, fmt.Sprintf(notOwnerNotCommitter, v.triggerer, v.triggerer)
	}
	if !v.isDryRunner &&
		v.allowOwnerIfSubmittable != cfgpb.Verifiers_GerritCQAbility_DRY_RUN &&
		v.allowOwnerIfSubmittable != cfgpb.Verifiers_GerritCQAbility_COMMIT {
		return false, fmt.Sprintf(ownerNotDryRunner, v.triggerer, v.triggerer)
	}
	if !v.isApproved {
		return false, noLGTM
	}
	// TODO(ddoman): return false if there is an unapproved dependeny
	// of which owner is not a committer.
	return true, ""
}

// verify returns true if the triggerer is authorized for the Run creation.
// Otherwise, it returns false w/ the reason.
func (v runCLVerifier) verify(mode run.Mode) (bool, string) {
	switch mode {
	case run.FullRun:
		return v.verifyFullRun()
	case run.DryRun, run.QuickDryRun:
		return v.verifyDryRun()
	default:
		panic(fmt.Errorf("unknown mode %q", mode))
	}
	panic(fmt.Errorf("this should not be reachable"))
	return false, ""
}

// CheckRunCreate verifies that the user(s) who triggered Run are authorized
// to create the Run for the CLs.
func CheckRunCreate(ctx context.Context, cg *prjcfg.ConfigGroup, cls []*run.RunCL, mode run.Mode) (CheckResult, error) {
	res := make(CheckResult, len(cls))
	for _, cl := range cls {
		v, err := newRunCLVerifier(ctx, cg, cl)
		if err != nil {
			return nil, errors.Annotate(err, "CL(%d)", cl.ID).Err()
		}
		if ok, failure := v.verify(mode); !ok {
			res[cl] = failure
			continue
		}
	}
	return res, nil
}
