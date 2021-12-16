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
	"fmt"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/run"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
)

type gerritCQAbilityErr struct {
	detail string
}

func (ge gerritCQAbilityErr) Error() string {
	return ge.detail
}

func isGerritCQAbilityErr(err error) bool {
	_, ok := err.(gerritCQAbilityErr)
	return ok
}

// checkGerritCQAbility runs various checks to ensure that
// the owner and triggerer can trigger the Run, based on ACLs and
// the configs set in the project config.
//
// Returns gerritCQAbilityErr if the Run is not allowed.
func checkGerritCQAbility(ctx context.Context, cg *prjcfg.ConfigGroup, r *run.Run, cls []*run.RunCL) error {
	for _, cl := range cls {
		triggerer := identity.Identity(cl.Trigger.Email)
		switch yes, err := isCommitter(ctx, triggerer, cg.Content.Verifiers); {
		case err != nil:
			return err
		case !yes:
			// Non-committer must be CL owner.
			if triggerer != r.Owner {
				return neitherCommitterNorOwner(cl, r.Mode)
			}
		}
	}
	return nil
}

func isCommitter(ctx context.Context, triggerer identity.Identity, v *cfgpb.Verifiers) (bool, error) {
	if auth.GetState(ctx) == nil {
		panic("state is nil")
	}
	if auth.GetState(ctx).DB() == nil {
		panic("db is nil")
	}
	if v.GerritCqAbility == nil {
		panic("gerrit cq ability is nil")
	}

	return auth.GetState(ctx).DB().IsMember(ctx, triggerer, v.GerritCqAbility.CommitterList)
}

func neitherCommitterNorOwner(cl *run.RunCL, mode run.Mode) gerritCQAbilityErr {
	runs := "runs"
	if mode == run.DryRun || mode == run.QuickDryRun {
		runs = "dry runs"
	}
	msg := fmt.Sprintf(
		"Only full committers, or the CL owner of %s are allowed to trigger CQ %s.",
		cl.ExternalID.MustURL(), runs,
	)

	return gerritCQAbilityErr{msg}
}
