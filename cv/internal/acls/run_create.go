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

	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/run"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
)

// CheckResult tells the result of an ACL check performed.
//
// LogEntries contains messages to be included in the Run, relevant
// to the check was performed.
//
// CheckResult can include LogEntries, either Ok is true or false.
type CheckResult struct {
	LogEntries []*run.LogEntry
	Ok         bool
}

func newInfoLog(ctx context.Context, label, format string, args ...interface{}) *run.LogEntry {
	return &run.LogEntry{
		Time: timestamppb.New(clock.Now(ctx)),
		Kind: &run.LogEntry_Info_{
			Info: &run.LogEntry_Info{
				Label:   label,
				Message: fmt.Sprintf(format, args...),
			},
		},
	}
}

func addRunCLLog(ctx context.Context, res *CheckResult, cl *run.RunCL, format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	res.LogEntries = append(res.LogEntries, newInfoLog(ctx, "RunCL", "[%s]: %s", cl.ExternalID.MustURL(), msg))
}

// CheckRunCreateACL verifies that the user(s) who triggered Run are authorized
// to create the Run for the CLs.
func CheckRunCreateACL(ctx context.Context, cg *prjcfg.ConfigGroup, cls []*run.RunCL) (CheckResult, error) {
	var res CheckResult
	for _, cl := range cls {
		triggerer, err := identity.MakeIdentity("user:" + cl.Trigger.Email)
		if err != nil {
			addRunCLLog(ctx, &res, cl, "the identity of the user who triggered Run on the CL is invalid: %q", cl.Trigger.Email)
			return res, err
		}

		switch yes, err := isCommitter(ctx, triggerer, cg.Content.Verifiers); {
		case err != nil:
			addRunCLLog(ctx, &res, cl, "failed to check committers")
			return res, err
		case !yes:
			// Non-committer must be CL owner.
			owner, err := cl.Detail.OwnerIdentity()
			if err != nil {
				addRunCLLog(ctx, &res, cl, "the identity of the CL owner is invalid")
				return res, err
			}
			if triggerer != owner {
				addRunCLLog(ctx, &res, cl, "only the full committers or CL owner can trigger runs.")
				return res, nil
			}
		}
	}
	res.LogEntries = append(res.LogEntries, newInfoLog(ctx, "CheckRunCreateACL", "All CLs passed ACL verification,"))
	res.Ok = true
	return res, nil
}

func isCommitter(ctx context.Context, one identity.Identity, v *cfgpb.Verifiers) (bool, error) {
	if groups := v.GetGerritCqAbility().GetCommitterList(); len(groups) > 0 {
		return auth.GetState(ctx).DB().IsMember(ctx, one, groups)
	}
	return false, nil
}
