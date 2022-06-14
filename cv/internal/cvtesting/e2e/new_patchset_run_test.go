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

	. "github.com/smartystreets/goconvey/convey"
	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/configs/prjcfg/prjcfgtest"
	gf "go.chromium.org/luci/cv/internal/gerrit/gerritfake"
	"go.chromium.org/luci/cv/internal/run"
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
				Name:          "analyzer",
				ModeAllowlist: []string{string(run.NewPatchsetRun)},
			},
		}}
		prjcfgtest.Create(ctx, lProject, cfg)

		Convey("A single patchset is uploaded", func() {
			So(ct.PMNotifier.UpdateConfig(ctx, lProject), ShouldBeNil)

			ct.AddCommitter("uploader-99")
			ct.GFake.AddFrom(gf.WithCIs(gHost, gf.ACLRestricted(lProject), gf.CI(
				gChangeFirst,
				gf.Updated(ct.Clock.Now()),
				gf.Project(gRepo), gf.Ref(gRef),
				gf.Owner("uploader-99"), gf.PS(1), gf.PSUploader(1, "uploader-99", ct.Clock.Now()),
			)))
			// Flush the full query
			ct.RunUntil(ctx, func() bool {
				return true
			})

			So(ct.PMNotifier.Poke(ctx, lProject), ShouldBeNil)
			ct.LogPhase(ctx, "CV notices the CL on CLUpdate")
			var qdr *run.Run

			ct.RunUntil(ctx, func() bool {
				return len(ct.LoadRunsOf(ctx, lProject)) > 0
			})

			So(qdr.Mode, ShouldEqual, run.NewPatchsetRun)

		})

		Convey("A single patchset is uploaded, and immediately commit-queued", func() {})

		Convey("A single patchset is uploaded, and commit-queued at the same time", func() {})

		Convey("A patchset is uploaded while a previous patchset upload run is executing", func() {})

		Convey("A patchset is uploaded after a previous patchset upload run is complete", func() {})
		Convey("An untriggered dependent CL is uploaded, but this shouldn't be added to a component just because of the NPR trigger.")
	})
}
