// Copyright 2021 The LUCI Authors.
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

package handler

import (
	"testing"
	"time"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/run"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestGerritCQAbilityTest(t *testing.T) {
	t.Parallel()

	Convey("GerritCQAbilityTest", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()
		authState := &authtest.FakeState{}
		ctx = auth.WithState(ctx, authState)

		const (
			lProject   = "chromium"
			gerritHost = "chromium-review.googlesource.com"
		)

		cg := prjcfg.ConfigGroup{
			Content: &cfgpb.ConfigGroup{
				Name: "branch_m100",
				Gerrit: []*cfgpb.ConfigGroup_Gerrit{
					{
						Url: "https://chromium-review.googlesource.com/",
						Projects: []*cfgpb.ConfigGroup_Gerrit_Project{
							{
								Name:      "chromium/src",
								RefRegexp: []string{"refs/heads/branch_m100"},
							},
						},
					},
				},
				Verifiers: &cfgpb.Verifiers{
					GerritCqAbility: &cfgpb.Verifiers_GerritCQAbility{},
				},
			},
		}
		rid := common.MakeRunID(lProject, ct.Clock.Now(), 1, []byte("deadbeef"))
		r := run.Run{
			ID:         rid,
			CreateTime: ct.Clock.Now().UTC().Add(-2 * time.Minute),
			StartTime:  ct.Clock.Now().UTC().Add(-1 * time.Minute),
			CLs:        common.CLIDs{1},
		}
		rCLs := []*run.RunCL{{
			ID:         1,
			Run:        datastore.MakeKey(ctx, run.RunKind, string(rid)),
			ExternalID: changelist.MustGobID(gerritHost, 1),
		}}

		Convey("With GerritCQAbility.CommiterList", func() {
			rCLs[0].Trigger = &run.Trigger{Email: "tr1@example.org"}
			authState.FakeDB = authtest.NewFakeDB(
				authtest.MockMembership("tr1@example.org", "grp1"),
			)

			Convey("If trigger != owner", func() {
				r.Owner = "owner@example.org"

				// returns nil, if trigger is a committer.
				cg.Content.Verifiers.GerritCqAbility.CommitterList = []string{"grp1"}
				err := checkGerritCQAbility(ctx, &cg, &r, rCLs)
				So(err, ShouldBeNil)

				// returns err, if trigger is not a committer.
				cg.Content.Verifiers.GerritCqAbility.CommitterList = []string{"grp2"}
				err = checkGerritCQAbility(ctx, &cg, &r, rCLs)
				So(err, ShouldErrLike, "Only full committers, or the CL owner")
				So(err, ShouldErrLike, changelist.MustGobID(gerritHost, 1).MustURL())
			})

			Convey("If trigger == owner", func() {
				r.Owner = identity.Identity(rCLs[0].Trigger.Email)

				// returns nil, if trigger is a committer.
				cg.Content.Verifiers.GerritCqAbility.CommitterList = []string{"grp1"}
				err := checkGerritCQAbility(ctx, &cg, &r, rCLs)
				So(err, ShouldBeNil)

				// returns nil, if trigger is not a committer.
				cg.Content.Verifiers.GerritCqAbility.CommitterList = []string{"grp2"}
				err = checkGerritCQAbility(ctx, &cg, &r, rCLs)
				So(err, ShouldBeNil)
			})
		})
	})
}
