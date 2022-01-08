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

package acls

import (
	"fmt"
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
	"go.chromium.org/luci/cv/internal/run/impl/state"

	. "github.com/smartystreets/goconvey/convey"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	//. "go.chromium.org/luci/common/testing/assertions"
)

func TestCheckRunCLsAccess(t *testing.T) {
	t.Parallel()

	const (
		lProject   = "chromium"
		gerritHost = "chromium-review.googlesource.com"
	)

	Convey("CheckRunClsAccess", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()
		authState := &authtest.FakeState{}
		ctx = auth.WithState(ctx, authState)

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
					GerritCqAbility: &cfgpb.Verifiers_GerritCQAbility{
						CommitterList: []string{"grp1"},
					},
				},
			},
		}
		authState.FakeDB = authtest.NewFakeDB(
			authtest.MockMembership("user:tr1@example.org", "grp1"),
		)

		rid := common.MakeRunID(lProject, ct.Clock.Now(), 1, []byte("deadbeef"))
		rs := state.RunState{
			Run: run.Run{
				ID:         rid,
				CreateTime: ct.Clock.Now().UTC().Add(-2 * time.Minute),
				StartTime:  ct.Clock.Now().UTC().Add(-1 * time.Minute),
				CLs:        common.CLIDs{1},
			},
		}

		// test helpers
		var rCLs []*run.RunCL
		addRunCL := func(id int64, trigger, owner string) {
			rCLs = append(rCLs, &run.RunCL{
				ID:         common.CLID(id),
				Run:        datastore.MakeKey(ctx, run.RunKind, string(rid)),
				ExternalID: changelist.MustGobID(gerritHost, id),
				Detail: &changelist.Snapshot{
					Kind: &changelist.Snapshot_Gerrit{
						Gerrit: &changelist.Gerrit{
							Host: gerritHost,
							Info: &gerritpb.ChangeInfo{
								Owner: &gerritpb.AccountInfo{
									Email: owner,
								},
							},
						},
					},
				},
				Trigger: &run.Trigger{Email: trigger},
			})
		}
		setCommitter := func(email string) {
			id, err := identity.MakeIdentity("user:" + email)
			So(err, ShouldBeNil)
			authState.FakeDB = authtest.NewFakeDB(authtest.MockMembership(id, "grp1"))
		}
		mustOK := func() {
			ok, err := CheckRunCLsAccess(ctx, &cg, &rs, rCLs)
			So(err, ShouldBeNil)
			So(ok, ShouldBeTrue)
		}
		mustFail := func(format string, args ...interface{}) {
			ok, err := CheckRunCLsAccess(ctx, &cg, &rs, rCLs)
			So(err, ShouldBeNil)
			So(ok, ShouldBeFalse)

			if format != "" {
				msg := fmt.Sprintf(format, args...)
				So(rs.LogEntries, ShouldNotBeEmpty)
				last := rs.LogEntries[len(rs.LogEntries)-1].GetInfo()
				So(last.Message, ShouldContainSubstring, msg)
			}
		}

		Convey("trigger != owner", func() {
			addRunCL(1, "tr1@example.org", "owner@example.org")

			// ok, if the trigger is a committer,
			setCommitter("tr1@example.org")
			mustOK()
			// not ok, otherwise.
			setCommitter("no1@example.org")
			mustFail("only the full committers or CL owner can trigger")

		})

		Convey("trigger == owner", func() {
			addRunCL(1, "tr1@example.org", "tr1@example.org")

			setCommitter("no1@example.org")
			mustOK()
			setCommitter("tr1@example.org")
			mustOK()
		})

		Convey("multiple owners", func() {
			addRunCL(1, "tr1@example.org", "tr1@example.org")
			addRunCL(2, "tr1@example.org", "ow1@example.org")

			// ok, if the trigger is a committer,
			setCommitter("tr1@example.org")
			mustOK()
			// not ok, otherwise.
			setCommitter("no1@example.org")
			mustFail("[%s]: only the full committers or", rCLs[1].ExternalID.MustURL())
		})
	})
}
