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

package pmcommon

import (
	"testing"
	"time"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/prjmanager/prjpb"
	"go.chromium.org/luci/cv/internal/run"
	"google.golang.org/protobuf/types/known/durationpb"

	. "github.com/smartystreets/goconvey/convey"
	// . "go.chromium.org/luci/common/testing/assertions"
)

func TestCanInstantlyTriggerCL(t *testing.T) {
	t.Parallel()

	Convey("CanInstantlyTriggerCL", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp(t)
		defer cancel()

		const triggerer = "user@example.com"
		pcl := &prjpb.PCL{
			Clid:               123,
			ConfigGroupIndexes: []int32{1},
			Triggers: &run.Triggers{
				CqVoteTrigger: &run.Trigger{
					Email: triggerer,
				},
			},
		}
		ct.AddMember(triggerer, common.InstantTriggerDogfooderGroup)
		cg := &prjcfg.ConfigGroup{
			Content: &cfgpb.ConfigGroup{
				CombineCls: &cfgpb.CombineCLs{
					StabilizationDelay: durationpb.New(1 * time.Minute),
				},
			},
		}
		getConfigGroupFn := func(pcl *prjpb.PCL) *prjcfg.ConfigGroup {
			So(pcl.GetConfigGroupIndexes(), ShouldHaveLength, 1)
			return cg
		}

		Convey("Work", func() {
			So(CanInstantlyTriggerCL(ctx, pcl, getConfigGroupFn), ShouldBeTrue)
		})

		Convey("Return false", func() {
			Convey("If pcl has no config group", func() {
				pcl.ConfigGroupIndexes = nil
				So(CanInstantlyTriggerCL(ctx, pcl, getConfigGroupFn), ShouldBeFalse)
			})
			Convey("If pcl has multiple config groups", func() {
				pcl.ConfigGroupIndexes = []int32{1, 2, 3}
				So(CanInstantlyTriggerCL(ctx, pcl, getConfigGroupFn), ShouldBeFalse)
			})
			Convey("If config group doesn't enable combined mode", func() {
				cg.Content.CombineCls = nil
				So(CanInstantlyTriggerCL(ctx, pcl, getConfigGroupFn), ShouldBeFalse)
			})
			Convey("If trigger is nil", func() {
				pcl.Triggers = nil
				So(CanInstantlyTriggerCL(ctx, pcl, getConfigGroupFn), ShouldBeFalse)
			})
			Convey("If CQ trigger is nil", func() {
				pcl.Triggers.CqVoteTrigger = nil
				So(CanInstantlyTriggerCL(ctx, pcl, getConfigGroupFn), ShouldBeFalse)
			})
			Convey("If trigger email is empty", func() {
				pcl.Triggers.CqVoteTrigger.Email = ""
				So(CanInstantlyTriggerCL(ctx, pcl, getConfigGroupFn), ShouldBeFalse)
			})
			Convey("If triggerer is not in dogfood", func() {
				ct.ResetMockedAuthDB(ctx)
				So(CanInstantlyTriggerCL(ctx, pcl, getConfigGroupFn), ShouldBeFalse)
			})
		})
	})
}
