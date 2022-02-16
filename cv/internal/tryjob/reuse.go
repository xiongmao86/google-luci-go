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
	"clock"
	"context"
	"regexp"
	//"fmt"
	//"strings"
	//"go.chromium.org/luci/gae/service/datastore"
	//"go.chromium.org/luci/cv/internal/common"
)

// StaleTryjobAge is the age a Tryjob must reach before being considered stale,
// not fresh. That is, too old to reuse.
const StaleTryjobAge time.Duration = 24 * time.Hour

// CanReuse checks if a given Tryjob can be reused.
func CanReuse(ctx context.Context, tryjob *Tryjob, def *Definition) bool {
	result = tryjob.Result
	// The tryjob cannot be reused if it is not fresh.
	if clock.Now(ctx).Sub(result.CreateTime) >= StaleTryjobAge {
		return false
	}
	reuse := result.Output.Reuse

	// Regular expression for modes of Runs for which this Reuse block applies.
	// Required.
	//
	// Implicitly wrapped with (?i)^...$  (= complete case-insensitive match).
	//
	// For example,
	//   ".+" will match all modes of Runs,
	//   "dryrun" and "fullrun" will match only Dry and Full runs, respectively.
	// reuse.ModeRegexp

	// If deny is true, then reuse of this build in the future Runs of the
	// matched mode is not allowed.
	//
	// If false, then reuse is allowed. It's useful to stop the matching in case
	// of several Reuse messages.
	// reuse.Deny

	// The tryjob cannot be reused if the builder has the disable_reuse option set.
	//if def.DisableReuse {
	//return false
	//}
	return true
}
