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

package tryjob

import (
	"context"
	"regexp"
	"time"

	"go.chromium.org/luci/common/clock"
)

// StaleTryjobAge is the age a Tryjob must reach before being considered stale,
// not fresh. That is, too old to reuse.
const StaleTryjobAge time.Duration = 24 * time.Hour

// CanReuse checks if a given Tryjob can be reused.
//
// Whether it can be reused may depend on the Requirement Definition for
// the project, and the mode of the reuser run.
//
// XXX: for Mode, we should use run.Mode, but package run cannot be imported as
// is because of an import cycle. run -> eventpb -> tryjob; probably run.Mode
// should be moved to common.
func CanReuse(ctx context.Context, tryjob *Tryjob, def *Definition, mode string) bool {
	result := tryjob.Result
	// The tryjob cannot be reused if it is not fresh.
	if clock.Now(ctx).Sub(result.CreateTime.AsTime()) >= StaleTryjobAge {
		return false
	}
	for _, reuse := range result.Output.Reuse {
		// ModeRegexp is a regexp for modes of Runs for which this Reuse block
		// applies; it is implicitly wrapped with (?i)^...$  (= complete
		// case-insensitive match). If Deny is set to true, reuse is disabled;
		// else it's enabled.
		//
		// XXX this is incomplete, the rules for this applies are actually
		// more complicated and at
		// https://source.corp.google.com/chromium_infra_internal/infra_internal/services/cq/buildbucket_util.py;l=95
		match, err := regexp.MatchString("(?i)^"+reuse.ModeRegexp+"$", mode)
		if err != nil {
			// log error and move on, skipping this block
		} else if match {
			if reuse.Deny {
				return false
			} else {
				break
			}
		}
	}

	// The tryjob cannot be reused if the builder has the disable_reuse option set.
	// XXX this cannot be added until DisableReuse is added to Definition.
	//if def.DisableReuse {
	//return false
	//}
	return true
}
