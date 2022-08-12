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

package quota

import (
	"context"
	"fmt"
	"strings"

	"go.chromium.org/luci/server/auth"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/run"
)

// StartRun reports a given Run start event into the matching quota Policy.
//
// If the Run shouldn't start due to out-of-quota, then
// returns quota.InsufficientQuota.
func StartRun(ctx context.Context, r *run.Run, cg *prjcfg.ConfigGroup) error {
	_, err := findUserLimit(ctx, cg, r)
	if err != nil {
		return err
	}

	// TODO(crbug.com/1335519): implement me
	return nil
}

// findUserLimit find a UserLimit applicable to a given Run.
func findUserLimit(ctx context.Context, cg *prjcfg.ConfigGroup, r *run.Run) (*cfgpb.UserLimit, error) {
	var found *cfgpb.UserLimit
	// 64 is an arbitrary number; guessing that most UserLimit(s) would have
	// < 64 group principals.
	groups := make([]string, 0, 64)
	for _, lim := range cg.Content.GetUserLimits() {
		groups = groups[:0]
		for _, id := range lim.GetPrincipals() {
			switch chunks := strings.Split(id, ":"); {
			case len(chunks) != 2:
				panic(fmt.Errorf("invalid Principal %q/%q: must be a bug in project config validation", lim.GetName(), id))
			case chunks[0] == "user" && chunks[1] == r.Owner.Email():
				found = lim
			case chunks[0] == "group":
				groups = append(groups, chunks[1])
			}
			if found != nil {
				break
			}
		}

		if found == nil && len(groups) > 0 {
			switch yes, err := auth.GetState(ctx).DB().IsMember(ctx, r.Owner, groups); {
			case err != nil:
				return nil, err
			case yes:
				found = lim
			}
		}
		if found != nil {
			break
		}
	}

	// Use the default limit, if no policy was found.
	if found == nil {
		return cg.Content.GetUserLimitDefault(), nil
	}
	return found, nil
}
