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

	"go.chromium.org/luci/cv/api/recipe/v1"
	"go.chromium.org/luci/cv/internal/tryjob"
)

// StaleTryjobAge is the age a Tryjob must reach before being considered stale,
// not fresh. That is, too old to reuse.
const StaleTryjobAge time.Duration = 24 * time.Hour

// CanReuseTryjob checks if a given Tryjob can be reused.
//
// There are 3 reasons why a tryjob may not be reuseable:
//  - It's too old.
//  - Reuse is disabled for the builder in the config.
//  - Reuse is disabled for this tryjob for a given mode,
//    based on recipe output.
//
// Any of the above 3 disqualifies it for reuse; however if it is fresh
// and reuse is not opted out or disabled, then it can be reused.
//
// TODO(qyearsley): for Mode, we should use run.Mode, but package run cannot be
// imported as is because of an import cycle: run -> eventpb -> tryjob;
// probably run.Mode should be moved to common.
func CanReuseTryjob(ctx context.Context, tryjob *tryjob.Tryjob, def *tryjob.Definition, mode string) bool {
	result := tryjob.Result
	// The tryjob cannot be reused if it is not fresh.
	if clock.Now(ctx).Sub(result.CreateTime.AsTime()) >= StaleTryjobAge {
		return false
	}
	// The tryjob cannot be reused if the output from the recipe
	// opts this particular job out of reuse for the given Run mode.
	if !canReuseForMode(ctx, result.Output.Reuse, mode) {
		return false
	}
	// The tryjob cannot be reused if the builder has the disable_reuse option
	// set.
	// TODO(qyearsley): Add this after DisableReuse is added to Definition.
	// if def.DisableReuse { return false }
	return true
}

// canReuseForMode checks whether reuse is allowed for a given mode,
// given a list of recipe.Output_Reuse rules.
//
// These reuse rules are output from a recipe, and can opt a particular
// tryjob out from reuse even if
func canReuseForMode(ctx context.Context, rules []*recipe.Output_Reuse, mode string) bool {
	// The order of the reuse rules matters, since we iterate in order and
	// return upon encountering the first matching rule.
	if len(rules) == 0 {
		return true
	}
	for _, rule := range rules {
		// ModeRegexp is a regexp for Run mode names for which this Reuse block
		// applies; it is implicitly wrapped with (?i)^...$  (= complete
		// case-insensitive match). If Deny is set to true, reuse is disabled;
		// else it's enabled.
		match, err := regexp.MatchString("(?i)^"+rule.ModeRegexp+"$", mode)
		if err != nil {
			return false // Deny reuse, for safety.
		} else if match {
			return !rule.Deny
		}
	}
	// If there are rules but none match, then reuse is disallowed.
	return false
}
