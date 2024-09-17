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

package e2e

import (
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg/prjcfgtest"
	gf "go.chromium.org/luci/cv/internal/gerrit/gerritfake"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/pubsub"
	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestCreatesMultiCLInstantTrigger(t *testing.T) {
	t.Parallel()

	Convey("CV creates 3 CLs Full Run, which succeeds", t, func() {
		/////////////////////////    Setup   ////////////////////////////////
		ct := Test{}
		ctx, cancel := ct.SetUp(t)
		defer cancel()

		const (
			lProject        = "infra"
			gHost           = "g-review.googlesource.com"
			gRepo           = "re/po"
			gRef            = "refs/heads/main"
			gChange1        = 11
			gChange2        = 22
			gChange3        = 33
			gPatchSet       = 6
			configGroupName = "main"
		)

		cfg := MakeCfgCombinable(configGroupName, gHost, gRepo, gRef, &cfgpb.Verifiers_Tryjob_Builder{
			Host: buildbucketHost,
			Name: fmt.Sprintf("%s/try/test-builder", lProject),
		})
		ct.BuildbucketFake.EnsureBuilders(cfg)
		prjcfgtest.Create(ctx, lProject, cfg)

		tStart := ct.Clock.Now()

		// Git Relationship: <base> -> ci2 -> ci3
		// ci2 cq-depends on ci1
		// user triggers a Run on ci3
		voter := gf.U("user-2")
		ci1 := gf.CI(
			gChange1, gf.Project(gRepo), gf.Ref(gRef),
			gf.PS(gPatchSet),
			gf.Owner("user-1"),
			gf.Updated(tStart),
			gf.Approve(),
			// gf.Desc(fmt.Sprintf("Test Change\n\nCq-Depend: %d", gChange2)),
		)
		ci2 := gf.CI(
			gChange2, gf.Project(gRepo), gf.Ref(gRef),
			gf.PS(gPatchSet),
			gf.Owner("user-1"),
			gf.Updated(tStart),
			gf.Approve(),
			gf.Desc(fmt.Sprintf("Test Change\n\nCq-Depend: %d", gChange1)),
		)
		ci3 := gf.CI(
			gChange3, gf.Project(gRepo), gf.Ref(gRef),
			gf.PS(gPatchSet),
			gf.Owner("user-1"),
			gf.Updated(tStart),
			gf.CQ(+2, tStart, gf.U("user-2")),
			gf.Approve(),
		)
		// Only a committer can trigger a FullRun for someone else' CL(s).
		ct.AddCommitter(voter.Email)
		ct.AddMember(voter.Email, common.InstantTriggerDogfooderGroup)
		ct.GFake.AddFrom(gf.WithCIs(gHost, gf.ACLRestricted(lProject), ci1, ci2, ci3))
		ct.GFake.SetDependsOn(gHost, ci3, ci2)

		/////////////////////////    Run CV   ////////////////////////////////
		ct.LogPhase(ctx, "CV discovers all CLs")
		So(ct.PMNotifier.UpdateConfig(ctx, lProject), ShouldBeNil)
		clids := make(common.CLIDs, 3)
		ct.RunUntil(ctx, func() bool {
			for i, change := range []int64{gChange1, gChange2, gChange3} {
				cl := ct.LoadGerritCL(ctx, gHost, change)
				if cl == nil {
					return false
				}
				clids[i] = cl.ID
			}
			return true
		})

		ct.LogPhase(ctx, "CV starts a Run with all 3 CLs")
		var r *run.Run
		ct.RunUntil(ctx, func() bool {
			r = ct.EarliestCreatedRunOf(ctx, lProject)
			return r != nil && r.Status == run.Status_RUNNING
		})
		So(r.Mode, ShouldEqual, run.FullRun)
		So(r.CLs, ShouldHaveLength, 3)
		for _, clid := range clids {
			So(r.CLs.Contains(clid), ShouldBeTrue)
		}
		So(r.RootCL, ShouldEqual, clids[2]) // ci3 is the root CL

		ct.LogPhase(ctx, "Tryjob launched with all CL")
		var buildID int64
		ct.RunUntil(ctx, func() bool {
			// Check whether the build has been successfully triggered and get the
			// build ID.
			r := ct.LoadRun(ctx, r.ID)
			if executions := r.Tryjobs.GetState().GetExecutions(); len(executions) > 0 {
				if eid := tryjob.LatestAttempt(executions[0]).GetExternalId(); eid != "" {
					_, buildID = tryjob.ExternalID(eid).MustParseBuildbucketID()
					return true
				}
			}
			return false
		})
		client := ct.BuildbucketFake.MustNewClient(ctx, buildbucketHost, lProject)
		b, err := client.GetBuild(ctx, &buildbucketpb.GetBuildRequest{
			Id: buildID,
		})
		So(err, ShouldBeNil)
		So(b.GetInput().GetGerritChanges(), ShouldResembleProto, []*buildbucketpb.GerritChange{
			{Host: gHost, Project: gRepo, Change: gChange1, Patchset: gPatchSet},
			{Host: gHost, Project: gRepo, Change: gChange2, Patchset: gPatchSet},
			{Host: gHost, Project: gRepo, Change: gChange3, Patchset: gPatchSet},
		})

		ct.LogPhase(ctx, "Tryjob has passed")
		ct.Clock.Add(time.Minute)
		ct.BuildbucketFake.MutateBuild(ctx, buildbucketHost, buildID, func(b *buildbucketpb.Build) {
			b.Status = buildbucketpb.Status_SUCCESS
			b.StartTime = timestamppb.New(ct.Clock.Now())
			b.EndTime = timestamppb.New(ct.Clock.Now())
		})

		ct.LogPhase(ctx, "CV submits the run and sends BQ and pubsub events")
		var finalRun *run.Run
		ct.RunUntil(ctx, func() bool {
			finalRun = ct.LoadRun(ctx, r.ID)
			if !run.IsEnded(finalRun.Status) {
				return false
			}
			if proj := ct.LoadProject(ctx, lProject); len(proj.State.GetComponents()) > 0 {
				return false
			}

			return true
		})

		for _, change := range []int64{gChange1, gChange2, gChange3} {
			cl := ct.LoadGerritCL(ctx, gHost, change)
			So(cl.IncompleteRuns.ContainsSorted(r.ID), ShouldBeFalse)
		}

		So(finalRun.Status, ShouldEqual, run.Status_SUCCEEDED)
		ci1 = ct.GFake.GetChange(gHost, gChange1).Info
		ci2 = ct.GFake.GetChange(gHost, gChange2).Info
		ci3 = ct.GFake.GetChange(gHost, gChange3).Info
		for _, ci := range []*gerritpb.ChangeInfo{ci1, ci2, ci3} {
			So(ci.GetStatus(), ShouldEqual, gerritpb.ChangeStatus_MERGED)
		}
		// verify submission order: [ci1, ci2, ci3]
		So(ci1.GetUpdated().AsTime(), ShouldHappenBefore, ci2.GetUpdated().AsTime())
		So(ci2.GetUpdated().AsTime(), ShouldHappenBefore, ci3.GetUpdated().AsTime())

		ct.LogPhase(ctx, "BQ export must complete")
		ct.RunUntil(ctx, func() bool { return ct.ExportedBQAttemptsCount() == 1 })

		ct.LogPhase(ctx, "RunEnded pubsub message must be sent")
		ct.RunUntil(ctx, func() bool { return len(ct.RunEndedPubSubTasks()) == 1 })
		pubsubTask := ct.RunEndedPubSubTasks()[0].Payload.(*pubsub.PublishRunEndedTask)
		So(pubsubTask.PublicId, ShouldEqual, r.ID.PublicID())
		So(pubsubTask.Status, ShouldEqual, run.Status_SUCCEEDED)
	})
}
