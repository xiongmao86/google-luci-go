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

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/impl/state"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
)

// CheckRunCLsAccess checks if the triggerer of given CLs have access to of each CL has access to the RunCLs.
//
// Returns true if user has access, false otherwise.
func CheckRunCLsAccess(ctx context.Context, cg *prjcfg.ConfigGroup, rs *state.RunState, cls []*run.RunCL) (bool, error) {
	label := "RunCLsAccess"

	for _, cl := range cls {
		trigger, err := identity.MakeIdentity("user:" + cl.Trigger.Email)
		if err != nil {
			rs.LogInfof(ctx, label, "[%s]: invalid trigger identity %q: %s",
				cl.ExternalID.MustURL(), cl.Trigger.Email, err)
			return false, err
		}

		switch yes, err := isCommitter(ctx, trigger, cg.Content.Verifiers); {
		case err != nil:
			rs.LogInfof(ctx, label, "failed to check comitters")
			return false, err
		case !yes:
			// Non-committer must be CL owner.
			owner, err := cl.Detail.OwnerIdentity()
			if err != nil {
				rs.LogInfof(ctx, label, "[%s]: invalid owner identity: %s",
					cl.ExternalID.MustURL(), err)
				return false, err
			}
			if trigger != owner {
				rs.LogInfof(ctx, label, "[%s]: only the full committers or CL owner can trigger runs.",
					cl.ExternalID.MustURL())
				return false, nil
			}
		}
	}
	return true, nil
}

func isCommitter(ctx context.Context, trigger identity.Identity, v *cfgpb.Verifiers) (bool, error) {
	return auth.GetState(ctx).DB().IsMember(ctx, trigger, v.GerritCqAbility.CommitterList)
}
