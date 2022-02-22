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

package execute

import (
	"context"
	"regexp"
	"time"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/logging"

	recipe "go.chromium.org/luci/cv/api/recipe/v1"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
)

// staleTryjobAge is the age a Tryjob must reach before being too old to reuse.
const staleTryjobAge time.Duration = 24 * time.Hour

// canReuseTryjob checks if a given Tryjob can be reused.
//
// There are 3 reasons why a tryjob may not be reuseable:
//  - The tryjob is too old to be reused.
//  - Reuse is disabled for the builder in the config.
//  - Reuse is disabled for this tryjob for a given mode.
func canReuseTryjob(ctx context.Context, tj *tryjob.Tryjob, def *tryjob.Definition, mode run.Mode) bool {
	result := tj.Result
	if result == nil {
		logging.Warningf(ctx, "canReuseTryjob called with a Tryjob with nil Result: %v", tj)
		return false
	}
	// The tryjob cannot be reused if it is not fresh.
	if clock.Now(ctx).Sub(result.CreateTime.AsTime()) >= staleTryjobAge {
		return false
	}
	// The tryjob cannot be reused if the output from the recipe
	// opts this particular job out of reuse for the given Run mode.
	if !canReuseForMode(ctx, result.GetOutput().GetReuse(), mode) {
		return false
	}
	// The tryjob cannot be reused if the builder has the DisableReuse set.
	// TODO(qyearsley): Add this after DisableReuse is added to Definition.
	return true
}

// canReuseForMode checks whether reuse is allowed for a given mode,
// given a list of recipe.Output_Reuse rules.
func canReuseForMode(ctx context.Context, rules []*recipe.Output_Reuse, mode run.Mode) bool {
	if len(rules) == 0 {
		return true
	}
	// The order of the reuse rules matters, since we iterate in order and
	// return upon encountering the first matching rule.
	for _, rule := range rules {
		// ModeRegexp is a regular expression for Run mode names for which this
		// Reuse block applies; it is case-insensitive and must match the whole
		// mode name. If Deny is true, reuse is disabled; else it's enabled.
		switch match, err := regexp.MatchString("(?i)^"+rule.ModeRegexp+"$", string(mode)); {
		case err != nil:
			logging.Warningf(ctx, "Could not match with regexp %q: %s", rule.ModeRegexp, err)
			return false // Deny reuse, for safety.
		case match:
			return !rule.Deny
		}
	}
	// If there are rules but none match, then reuse is disallowed.
	return false
}
