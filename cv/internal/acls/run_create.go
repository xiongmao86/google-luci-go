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

type clInfo struct {
	committerGroups []string
	dryRunnerGroups []string
	externalID      changelist.ExternalID
	owner           identity.Identity
	triggerer       identity.Identity

	allowOwnerIfSubmittable cfgpb.Verifiers_GerritCQAbility_CQAction
}

func (i clInfo) isCommitter(ctx context.Context) (bool, error) {
	if len(i.committerGroups) > 0 {
		return auth.GetState(ctx).DB().IsMember(ctx, i.triggerer, i.committerGroups)
	}
	return false, nil
}

func (i clInfo) isDryRunner(ctx context.Context) (bool, error) {
	if len(i.dryRunnerGroups) > 0 {
		return auth.GetState(ctx).DB().IsMember(ctx, i.triggerer, i.dryRunnerGroups)
	}
	return false, nil
}

func (i clInfo) isApproved(ctx context.Context) (bool, error) {
	// Use the latest snapshot to find the approval status.
	fresh, err := i.externalID.Load(ctx)
	switch {
	case err != nil:
		return false, errors.Annotate(err, "fetching the latest CL entity").Err()
	case fresh == nil:
		// The CL entity no longer exists?
		return false, errors.New("FIXME bug in CV; CL entity is nil")
	}
	yes, err := fresh.Snapshot.IsSubmittable()
	return yes, errors.Annotate(err, "checking if CL is submittable").Err()
}

func evaluateRunCL(ctx context.Context, cg *prjcfg.ConfigGroup, cl *run.RunCL) (clInfo, error) {
	var err error
	var triggerer, owner identity.Identity
	if triggerer, err = identity.MakeIdentity("user:" + cl.Trigger.Email); err != nil {
		return clInfo{}, errors.Annotate(err, "triggerer %q", cl.Trigger.Email).Err()
	}
	if owner, err = cl.Detail.OwnerIdentity(); err != nil {
		return clInfo{}, errors.Annotate(err, "CL owner identity").Err()
	}
	gVerifier := cg.Content.Verifiers.GetGerritCqAbility()
	return clInfo{
		allowOwnerIfSubmittable: gVerifier.GetAllowOwnerIfSubmittable(),
		committerGroups:         gVerifier.GetCommitterList(),
		dryRunnerGroups:         gVerifier.GetDryRunAccessList(),
		externalID:              cl.ExternalID,
		owner:                   owner,
		triggerer:               triggerer,
	}, nil
}

func canCreateFullRun(ctx context.Context, info clInfo) (bool, string, error) {
	// A committer can run a full run, as long as the CL has been approved.
	isCommitter, err := info.isCommitter(ctx)
	if err != nil {
		return false, "", errors.Annotate(err, "checking %q is a committer", info.triggerer).Err()
	}
	if isCommitter {
		switch isApproved, err := info.isApproved(ctx); {
		case err != nil:
			return false, "", errors.Annotate(err, "checking if CL is approved").Err()
		case isApproved:
			return true, "", nil
		}
		return false, noLGTM, nil
	}

	// A non-committer can trigger a full-run,
	// if all of the following conditions are met.
	//
	// 1) triggerer == owner
	// 2) triggerer is a dry-runner OR cg.AllowOwnerIfSubmittable == COMMIT
	// 3) the CL has been approved in Gerrit.
	//
	// Note that a dry-runner can trigger a full-run for own CLs that
	// have been approved in Gerrit.
	//
	// For more context, crbug.com/692611 and go/cq-after-lgtm.
	if info.triggerer != info.owner {
		return false, fmt.Sprintf(notOwnerNotCommitter, info.triggerer, info.triggerer), nil
	}
	isDryRunner, err := info.isDryRunner(ctx)
	if err != nil {
		return false, "", errors.Annotate(err, "checking %q is a dry runner", info.triggerer).Err()
	}
	if !isDryRunner && info.allowOwnerIfSubmittable != cfgpb.Verifiers_GerritCQAbility_COMMIT {
		return false, fmt.Sprintf(ownerNotCommitter, info.triggerer, info.triggerer), nil
	}
	isApproved, err := info.isApproved(ctx)
	if err != nil {
		return false, "", errors.Annotate(err, "checking if CL appro ed").Err()
	}
	if !isApproved {
		return false, noLGTM, nil
	}
	return true, "", nil
}

func canCreateDryRun(ctx context.Context, info clInfo) (bool, string, error) {
	// A committer can trigger a [Quick]DryRun w/o approval for own CLs.
	isCommitter, err := info.isCommitter(ctx)
	if err != nil {
		return false, "", errors.Annotate(err, "checking %q is a committer", info.triggerer).Err()
	}
	if isCommitter {
		if info.triggerer == info.owner {
			return true, "", nil
		}
		// In order for a committer to trigger a dry-run for
		// someone else' CL, all the dependencies, of which owner
		// is not a committer, must be approved in Gerrit.
		//
		// TODO(ddoman): return false if there is an unapproved dependeny
		// of which owner is not a committer.
		return true, "", nil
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
	if info.triggerer != info.owner {
		return false, fmt.Sprintf(notOwnerNotCommitter, info.triggerer, info.triggerer), nil
	}

	isDryRunner, err := info.isDryRunner(ctx)
	if err != nil {
		return false, "", errors.Annotate(err, "checking %q is a dry runner", info.triggerer).Err()
	}
	if !isDryRunner {
		switch info.allowOwnerIfSubmittable {
		case cfgpb.Verifiers_GerritCQAbility_DRY_RUN:
		case cfgpb.Verifiers_GerritCQAbility_COMMIT:
		default:
			return false, fmt.Sprintf(ownerNotDryRunner, info.triggerer, info.triggerer), nil
		}
		isApproved, err := info.isApproved(ctx)
		if err != nil {
			return false, "", errors.Annotate(err, "checking if CL appro ed").Err()
		}
		if !isApproved {
			return false, noLGTM, nil
		}
	}
	// TODO(ddoman): return false if there is an unapproved dependeny
	// of which owner is not a committer.
	return true, "", nil
}

// CheckRunCreate verifies that the user(s) who triggered Run are authorized
// to create the Run for the CLs.
func CheckRunCreate(ctx context.Context, cg *prjcfg.ConfigGroup, cls []*run.RunCL, mode run.Mode) (CheckResult, error) {
	res := make(CheckResult, len(cls))
	for _, cl := range cls {
		info, err := evaluateRunCL(ctx, cg, cl)
		if err != nil {
			return nil, errors.Annotate(err, "CL(%d)", cl.ID).Err()
		}

		ok, msg, err := false, "", nil
		switch mode {
		case run.FullRun:
			ok, msg, err = canCreateFullRun(ctx, info)
		case run.DryRun, run.QuickDryRun:
			ok, msg, err = canCreateDryRun(ctx, info)
		default:
			panic(fmt.Errorf("unknown mode %q", mode))
		}

		switch {
		case err != nil:
			return nil, errors.Annotate(err, "CL(%d)", cl.ID).Err()
		case !ok:
			res[cl] = msg
		}
	}
	return res, nil
}
