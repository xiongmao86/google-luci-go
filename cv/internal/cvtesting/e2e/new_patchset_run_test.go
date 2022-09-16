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

package e2e

import (
	"testing"
	"time"

	. "github.com/smartystreets/goconvey/convey"
	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/configs/prjcfg/prjcfgtest"
	gf "go.chromium.org/luci/cv/internal/gerrit/gerritfake"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/gae/service/datastore"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestNewPatchsetUploadRun(t *testing.T) {
	//t.Parallel()
	Convey("Non-combinable", t, func() {
		ct := Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		const lProject = "infra"
		const gHost = "g-review"
		const gRepo = "re/po"
		const gRef = "refs/heads/main"
		const gChangeFirst = 1001

		cfg := MakeCfgSingular("cg0", gHost, gRepo, gRef)
		cfg.ConfigGroups[0].Verifiers.Tryjob = &cfgpb.Verifiers_Tryjob{Builders: []*cfgpb.Verifiers_Tryjob_Builder{
			{
				Name:          "testproject/testbucket/staticanalyzer",
				ModeAllowlist: []string{string(run.NewPatchsetRun)},
			},
		}}
		prjcfgtest.Create(ctx, lProject, cfg)

		Convey("A single patchset is uploaded", func() {
			So(ct.PMNotifier.UpdateConfig(ctx, lProject), ShouldBeNil)
			updated := ct.Clock.Now().Add(time.Minute)
			ct.AddCommitter("uploader-99")
			ct.AddNewPatchsetRunner("uploader-99")
			ct.GFake.AddFrom(gf.WithCIs(gHost, gf.ACLRestricted(lProject), gf.CI(
				gChangeFirst,
				gf.Updated(updated),
				gf.Project(gRepo), gf.Ref(gRef),
				gf.Owner("uploader-99"), gf.PS(1), gf.PSUploader(1, "uploader-99", updated),
				gf.CQ(0, time.Time{}, "uploader-99"),
			)))
			// Flush the full query
			ct.RunUntil(ctx, func() bool {
				return true
			})

			So(ct.PMNotifier.Poke(ctx, lProject), ShouldBeNil)
			var rs []*run.Run
			ct.RunUntil(ctx, func() bool {
				rs = ct.LoadRunsOf(ctx, lProject)
				return len(rs) > 0
			})
			So(rs, ShouldHaveLength, 1)
			So(rs[0].Mode, ShouldEqual, run.NewPatchsetRun)
			ct.Clock.Add(5 * time.Minute)
			Convey("And then commit-queued", func() {
				ct.GFake.MutateChange(gHost, gChangeFirst, func(c *gf.Change) {
					gf.CQ(2, ct.Clock.Now(), "uploader-99")(c.Info)
					c.Info.Updated = timestamppb.New(ct.Clock.Now())
				})
				So(ct.GFake.GetChange(gHost, gChangeFirst).Info.Labels["Commit-Queue"].All[0].Value, ShouldEqual, 2)
				ct.RunUntil(ctx, func() bool {
					savedCL := &changelist.CL{ID: 1}
					So(datastore.Get(ctx, savedCL), ShouldBeNil)
					l := savedCL.Snapshot.GetGerrit().GetInfo().GetLabels()
					cql := l["Commit-Queue"]
					ais := cql.GetAll()
					if len(ais) == 0 {
						return false
					}
					for _, ai := range ais {
						So(ai.Value, ShouldEqual, 2)
					}
					// So datastore already has the vote.
					rs = ct.LoadRunsOf(ctx, lProject)
					for _, r := range rs {
						return r.Mode == run.FullRun
					}
					return false
				})
				So(rs, ShouldHaveLength, 2)
				modes := make(map[run.Mode]bool)
				for _, r := range rs {
					modes[r.Mode] = true
				}
				So(modes[run.NewPatchsetRun], ShouldBeTrue)
				So(modes[run.FullRun], ShouldBeTrue)
			})
			Convey("And then a new patchset is uploaded", func() {
				originalID := rs[0].ID
				now := ct.Clock.Now()
				ct.GFake.MutateChange(gHost, gChangeFirst, func(c *gf.Change) {
					gf.PS(2)(c.Info)
					gf.PSUploader(2, "uploader-100", now)(c.Info)
					c.Info.Updated = timestamppb.New(now)
				})
				ct.RunUntil(ctx, func() bool {
					cl := ct.LoadGerritCL(ctx, gHost, gChangeFirst)
					if cl != nil && cl.Snapshot.Patchset == 2 {
						return true
					}
					return false
				})
				var newRun *run.Run
				ct.RunUntil(ctx, func() bool {
					runs := ct.LoadRunsOf(ctx, lProject)
					if runs[0].Status == run.Status_RUNNING {
						// start debugging
						_ = runs[0]
					}
					//fmt.Printf("\n-----%s-----\n", runs[0].Status)
					for _, r := range runs {
						if r.ID != originalID {
							// The new run has been created.
							newRun = r
							return true
						}
					}
					return false
				})

				So(newRun, ShouldNotBeNil)
				So(newRun.Mode, ShouldEqual, run.NewPatchsetRun)
			})
		})

		Convey("A single patchset is uploaded, and commit-queued at the same time", func() {
			So(ct.PMNotifier.UpdateConfig(ctx, lProject), ShouldBeNil)
			updated := ct.Clock.Now().Add(time.Minute)
			ct.AddCommitter("uploader-99")
			ct.GFake.AddFrom(gf.WithCIs(gHost, gf.ACLRestricted(lProject), gf.CI(
				gChangeFirst,
				gf.Updated(updated),
				gf.Project(gRepo), gf.Ref(gRef),
				gf.Owner("uploader-99"), gf.PS(1), gf.PSUploader(1, "uploader-99", updated),
				gf.CQ(2),
			)))
			// Flush the full query
			ct.RunUntil(ctx, func() bool {
				return true
			})

			So(ct.PMNotifier.Poke(ctx, lProject), ShouldBeNil)
			ct.LogPhase(ctx, "CV notices the CL on CLUpdate")

			var rs []*run.Run
			ct.RunUntil(ctx, func() bool {
				rs = ct.LoadRunsOf(ctx, lProject)
				return len(rs) > 1
			})
			So(rs, ShouldHaveLength, 2)
			modes := make(map[run.Mode]bool, 2)
			for _, r := range rs {
				modes[r.Mode] = true
			}
			So(modes[run.NewPatchsetRun], ShouldBeTrue)
			So(modes[run.FullRun], ShouldBeTrue)
		})

		Convey("A patchset is uploaded after a previous patchset upload run is complete", func() {})
		Convey("An untriggered dependent CL is uploaded, but this shouldn't be added to a component just because of the NPR trigger.", func() {})
		Convey("If user is not authorized then the new patchset run is immediately cancelled", func() {})
	})
	Convey("Combinable", t, func() {})
}
