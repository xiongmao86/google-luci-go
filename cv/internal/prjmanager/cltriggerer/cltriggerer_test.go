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

package cltriggerer

import (
	"context"
	"fmt"
	"testing"
	"time"

	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq/tqtesting"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/configs/prjcfg/prjcfgtest"
	"go.chromium.org/luci/cv/internal/cvtesting"
	gf "go.chromium.org/luci/cv/internal/gerrit/gerritfake"
	"go.chromium.org/luci/cv/internal/gerrit/gobmap/gobmaptest"
	"go.chromium.org/luci/cv/internal/gerrit/trigger"
	gerritupdater "go.chromium.org/luci/cv/internal/gerrit/updater"
	"go.chromium.org/luci/cv/internal/prjmanager"
	"go.chromium.org/luci/cv/internal/prjmanager/prjpb"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
	// . "go.chromium.org/luci/common/testing/assertions"
)

func TestTriggerer(t *testing.T) {
	t.Parallel()

	const (
		project        = "chromium"
		gHost          = "x-review"
		gRepo          = "repo"
		owner          = "owner@example.org"
		voterAccountID = 9978561

		// These are the Gerrit change nums, not the ID of change.CL{} entities.
		change1 = 12131
		change2 = 22312
		change3 = 32158
	)

	Convey("Triggerer", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp(t)
		defer cancel()
		now := ct.Clock.Now()

		// Set mockup data with CLs and Project.
		mockCI := func(change int) {
			ci := gf.CI(change, gf.PS(1), gf.Project(gRepo),
				gf.Ref("refs/heads/main"), gf.Owner(owner))
			ct.GFake.CreateChange(&gf.Change{
				Host: gHost,
				ACLs: gf.ACLRestricted(project),
				Info: ci,
			})
		}
		mockCI(change1)
		mockCI(change2)
		mockCI(change3)
		cfg := makeConfig(gHost, gRepo)
		prjcfgtest.Create(ctx, project, cfg)
		_ = prjcfgtest.MustExist(ctx, project)
		gobmaptest.Update(ctx, project)

		// Run the real CL Updater for realistic CL Snapshot in datastore.
		pmNotifier := prjmanager.NewNotifier(ct.TQDispatcher)
		tjNotifier := tryjob.NewNotifier(ct.TQDispatcher)
		clMutator := changelist.NewMutator(ct.TQDispatcher, pmNotifier, nil, tjNotifier)
		clUpdater := changelist.NewUpdater(ct.TQDispatcher, clMutator)
		gerritupdater.RegisterUpdater(clUpdater, ct.GFactory())
		triggerer := New(pmNotifier, ct.GFactory())
		refreshCL := func() {
			for _, change := range []int64{change1, change2, change3} {
				So(clUpdater.TestingForceUpdate(ctx, &changelist.UpdateCLTask{
					LuciProject: project,
					ExternalId:  string(changelist.MustGobID(gHost, change)),
				}), ShouldBeNil)
			}
		}
		refreshCL()
		loadCL := func(change int64) *changelist.CL {
			cl, err := changelist.MustGobID(gHost, change).Load(ctx)
			So(err, ShouldBeNil)
			So(cl, ShouldNotBeNil)
			return cl
		}
		schedule := func(origin int64, changes ...int64) *prjpb.TriggeringCLsTask {
			task := &prjpb.TriggeringCLsTask{LuciProject: project}
			dl := timestamppb.New(now.Add(prjpb.MaxTriggeringCLDuration))
			task.TriggeringCls = nil
			originCL := loadCL(origin)
			for _, change := range changes {
				cl := loadCL(change)
				task.TriggeringCls = append(task.TriggeringCls, &prjpb.TriggeringCL{
					Clid:        int64(cl.ID),
					OriginClid:  int64(originCL.ID),
					OperationId: fmt.Sprintf("cl-%d-123", change),
					Deadline:    dl,
					Trigger: &run.Trigger{
						Mode:            string(run.FullRun),
						GerritAccountId: voterAccountID,
					},
				})
			}

			So(datastore.RunInTransaction(ctx, func(tctx context.Context) error {
				return triggerer.Schedule(tctx, task)
			}, nil), ShouldBeNil)
			return task
		}
		pstate := &prjpb.PState{TriggeringCls: []*prjpb.TriggeringCL{}}
		setTriggeringPState := func(tcls ...*prjpb.TriggeringCL) {
			pstate.TriggeringCls = append([]*prjpb.TriggeringCL{}, tcls...)
			prj := &prjmanager.Project{ID: project, State: pstate}
			So(datastore.Put(ctx, prj), ShouldBeNil)
		}
		findCQVoteTrigger := func(info *gerritpb.ChangeInfo) *run.Trigger {
			trs := trigger.Find(&trigger.FindInput{ChangeInfo: info})
			if trs == nil {
				return nil
			}
			return trs.CqVoteTrigger
		}

		Convey("Votes", func() {
			// update pstate and schedule a TQ with change1 and change2.
			task := schedule(
				change3,          // origin
				change1, change2, // changes to vote,
			)
			setTriggeringPState(task.TriggeringCls...)
			ct.TQ.Run(ctx, tqtesting.StopAfterTask(prjpb.TriggerProjectCLTaskClass))
			So(ct.FailedTQTasks, ShouldHaveLength, 0)

			// change1 should have a CQ vote now by the voter,
			ci1 := ct.GFake.GetChange(gHost, int(change1)).Info
			v1 := findCQVoteTrigger(ci1)
			So(v1.GetMode(), ShouldEqual, string(run.FullRun))
			So(v1.GetGerritAccountId(), ShouldEqual, voterAccountID)
			So(ci1, gf.ShouldLastMessageContain,
				fmt.Sprintf("Triggered by %s", loadCL(change3).ExternalID.MustURL()))

			// So change2 does.
			ci2 := ct.GFake.GetChange(gHost, int(change2)).Info
			v2 := findCQVoteTrigger(ci2)
			So(v2.GetMode(), ShouldEqual, string(run.FullRun))
			So(v2.GetGerritAccountId(), ShouldEqual, voterAccountID)
			So(ci2, gf.ShouldLastMessageContain,
				fmt.Sprintf("Triggered by %s", loadCL(change3).ExternalID.MustURL()))
		})
		Convey("skips processing TriggeringCL", func() {
			task := schedule(
				change3,          // origin
				change1, change2, // changes to vote,
			)
			setTriggeringPState(task.TriggeringCls...)

			Convey("if expired", func() {
				ct.Clock.Add(prjpb.MaxTriggeringCLDuration + time.Minute)
			})
			Convey("if the CL is no longer tracked in PState.TriggeringCLs", func() {
				setTriggeringPState()
			})
			Convey("if the tracked task op ID is different", func() {
				tcl1 := proto.Clone(task.TriggeringCls[0]).(*prjpb.TriggeringCL)
				tcl1.OperationId = "something_different"
				tcl2 := proto.Clone(task.TriggeringCls[1]).(*prjpb.TriggeringCL)
				tcl2.OperationId = "something_else_different"
				setTriggeringPState(tcl1, tcl2)
			})

			ct.TQ.Run(ctx, tqtesting.StopAfterTask(prjpb.TriggerProjectCLTaskClass))
			So(ct.FailedTQTasks, ShouldHaveLength, 0)
			// change1 and change2 should NOT have a CQ vote.
			ci1 := ct.GFake.GetChange(gHost, int(change1)).Info
			So(findCQVoteTrigger(ci1), ShouldBeNil)
			ci2 := ct.GFake.GetChange(gHost, int(change2)).Info
			So(findCQVoteTrigger(ci2), ShouldBeNil)
		})
	})
}

func makeConfig(gHost string, gRepo string) *cfgpb.Config {
	return &cfgpb.Config{
		ConfigGroups: []*cfgpb.ConfigGroup{
			{
				Name: "main",
				Gerrit: []*cfgpb.ConfigGroup_Gerrit{
					{
						Url: "https://" + gHost + "/",
						Projects: []*cfgpb.ConfigGroup_Gerrit_Project{
							{
								Name:      gRepo,
								RefRegexp: []string{"refs/heads/main"},
							},
						},
					},
				},
				Verifiers: &cfgpb.Verifiers{
					Tryjob: &cfgpb.Verifiers_Tryjob{
						Builders: []*cfgpb.Verifiers_Tryjob_Builder{
							{
								Name:          "linter",
								ModeAllowlist: []string{string(run.NewPatchsetRun)},
							},
						},
					},
				},
			},
		},
	}
}
