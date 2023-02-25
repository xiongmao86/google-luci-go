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
	"testing"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	apipb "go.chromium.org/luci/cv/api/v1"

	. "github.com/smartystreets/goconvey/convey"
)

func TestIsTriggeringConditionMet(t *testing.T) {
	t.Parallel()

	Convey("IsTriggeringConditionMet", t, func() {
		pa := &cfgpb.ConfigGroup_PostAction{Name: "action q"}
		addCond := func(m string, sts ...apipb.Run_Status) {
			pa.Conditions = append(pa.Conditions, &cfgpb.ConfigGroup_PostAction_TriggeringCondition{
				Mode:     m,
				Statuses: sts,
			})
		}
		shouldMeet := func(m string, st apipb.Run_Status) {
			So(IsTriggeringConditionMet(pa, m, st), ShouldBeTrue)
		}
		shouldNotMeet := func(m string, st apipb.Run_Status) {
			So(IsTriggeringConditionMet(pa, m, st), ShouldBeFalse)
		}

		addCond("DRY_RUN", apipb.Run_SUCCEEDED, apipb.Run_CANCELLED)
		addCond("FULL_RUN", apipb.Run_SUCCEEDED, apipb.Run_FAILED)
		addCond("CUSTOM_RUN", apipb.Run_SUCCEEDED)

		Convey("dry_run mode", func() {
			shouldMeet("DRY_RUN", apipb.Run_SUCCEEDED)
			shouldMeet("DRY_RUN", apipb.Run_CANCELLED)
			shouldNotMeet("DRY_RUN", apipb.Run_FAILED)
		})
		Convey("full_run mode", func() {
			shouldMeet("FULL_RUN", apipb.Run_SUCCEEDED)
			shouldNotMeet("FULL_RUN", apipb.Run_CANCELLED)
			shouldMeet("FULL_RUN", apipb.Run_FAILED)
		})
		Convey("custom_run mode", func() {
			shouldMeet("CUSTOM_RUN", apipb.Run_SUCCEEDED)
			shouldNotMeet("CUSTOM_RUN", apipb.Run_CANCELLED)
			shouldNotMeet("CUSTOM_RUN", apipb.Run_FAILED)
		})
		Convey("a not matched run mode", func() {
			shouldNotMeet("MY_RUN", apipb.Run_SUCCEEDED)
			shouldNotMeet("MY_RUN", apipb.Run_CANCELLED)
			shouldNotMeet("MY_RUN", apipb.Run_FAILED)
		})
	})
}
