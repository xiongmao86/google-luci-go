// Copyright 2024 The LUCI Authors.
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

package pmcommon

import (
	"context"
	"fmt"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/logging"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/prjmanager/prjpb"
)

// CanInstantlyTriggerCL tells whether the provided CL is eligible for
// instant triggering.
//
// This means CL meets following conditions
//   - has exactly 1 config group watch the CL
//   - the config group enables combine CL (as of Mar 2024, only chromeOS does
//     that)
//   - has active CQ trigger
//   - the voter of the CQ trigger is a dogfooder of instant trigger feature
func CanInstantlyTriggerCL(ctx context.Context, pcl *prjpb.PCL, getConfigGroupFn func(*prjpb.PCL) *prjcfg.ConfigGroup) bool {
	if len(pcl.GetConfigGroupIndexes()) != 1 {
		return false
	}
	cg := getConfigGroupFn(pcl)
	switch {
	case cg.Content.GetCombineCls() == nil:
		// instant trigger only applies to config group with combined_cls mode
		// enabled.
		return false
	case pcl.Triggers == nil:
		return false
	case pcl.Triggers.GetCqVoteTrigger() == nil:
		return false
	case pcl.Triggers.GetCqVoteTrigger().GetEmail() == "":
		return false
	}
	triggerer := pcl.Triggers.GetCqVoteTrigger().GetEmail()
	triggererIdentity, err := identity.MakeIdentity(fmt.Sprintf("%s:%s", identity.User, triggerer))
	if err != nil {
		logging.Errorf(ctx, "failed to construct triggerer identity of %s: %s", triggerer, err)
		return false
	}
	return common.IsInstantTriggerDogfooder(ctx, triggererIdentity)
}
