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

package triager

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/logging"

	"go.chromium.org/luci/cv/internal/common"
)

// earliest returns the earliest of the non-zero time instances.
//
// Returns zero time.Time if no non-zero instances were given.
func earliest(ts ...time.Time) time.Time {
	var res time.Time
	var remaining []time.Time
	// Find first non-zero.
	for i, t := range ts {
		if !t.IsZero() {
			res = t
			remaining = ts[i+1:]
			break
		}
	}
	for _, t := range remaining {
		// res is guaranteed non-zero if this loop iterates.
		if !t.IsZero() && t.Before(res) {
			res = t
		}
	}
	return res
}

func isSameTime(t time.Time, pb *timestamppb.Timestamp) bool {
	if pb == nil {
		return t.IsZero()
	}
	return pb.AsTime().Equal(t)
}

// canInstantTriggerCL tells whether the provided CL is eligible for
// instant triggering.
//
// This means CL meets following conditions
//   - has exactly 1 config group watch the CL
//   - the config group enables combine CL (as of Mar 2024, only chromeOS does
//     that)
//   - has active CQ trigger
//   - the voter of the CQ trigger is a dogfooder of instant trigger feature
func canInstantTriggerCL(ctx context.Context, info *clInfo, pm pmState) bool {
	if len(info.pcl.GetConfigGroupIndexes()) != 1 {
		return false
	}
	cg := pm.ConfigGroup(info.pcl.GetConfigGroupIndexes()[0])
	if cg.Content.GetCombineCls() == nil {
		// instant trigger only applies to config group with combined_cls mode
		// enabled.
		return false
	}
	switch {
	case info.pcl.Triggers.GetCqVoteTrigger() == nil:
		return false
	case info.pcl.Triggers.GetCqVoteTrigger().GetEmail() == "":
		return false
	}
	triggerer := info.pcl.Triggers.GetCqVoteTrigger().GetEmail()
	triggererIdentity, err := identity.MakeIdentity(fmt.Sprintf("%s:%s", identity.User, triggerer))
	if err != nil {
		logging.Errorf(ctx, "failed to construct triggerer identity of %s: %s", triggerer, err)
		return false
	}
	return common.IsInstantTriggerDogfooder(ctx, triggererIdentity)
}
