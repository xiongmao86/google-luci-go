// Copyright 2023 The LUCI Authors.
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

package postaction

import (
	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	apipb "go.chromium.org/luci/cv/api/v1"
)

// IsTriggeringConditionMet returns true if at least one of the triggering conditions
// in a given PostAction config is met.
func IsTriggeringConditionMet(act *cfgpb.ConfigGroup_PostAction, mode string, status apipb.Run_Status) bool {
	for _, cond := range act.GetConditions() {
		if cond.GetMode() != mode {
			continue
		}
		for _, st := range cond.GetStatuses() {
			if st == status {
				return true
			}
		}
	}
	return false
}
