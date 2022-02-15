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

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"

	gerritpb "go.chromium.org/luci/common/proto/gerrit"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/run"

	. "github.com/smartystreets/goconvey/convey"
)

func TestCheckRunCLs(t *testing.T) {
	t.Parallel()

	const (
		lProject   = "chromium"
		gerritHost = "chromium-review.googlesource.com"
		committers = "committer-group"
		dryRunners = "dry-runner-group"
	)

	Convey("CheckRunCreate", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()
		cg := prjcfg.ConfigGroup{
			Content: &cfgpb.ConfigGroup{
				Verifiers: &cfgpb.Verifiers{
					GerritCqAbility: &cfgpb.Verifiers_GerritCQAbility{
						CommitterList:    []string{committers},
						DryRunAccessList: []string{dryRunners},
					},
				},
			},
		}

		authState := &authtest.FakeState{FakeDB: authtest.NewFakeDB()}
		ctx = auth.WithState(ctx, authState)
		addMember := func(email, grp string) {
			id, err := identity.MakeIdentity("user:" + email)
			So(err, ShouldBeNil)
			authState.FakeDB.(*authtest.FakeDB).AddMocks(authtest.MockMembership(id, grp))
		}
		addCommitter := func(email string) {
			addMember(email, committers)
		}
		addDryRunner := func(email string) {
			addMember(email, dryRunners)
		}

		// test helpers
		var rCLs []*run.RunCL
		rid := common.MakeRunID(lProject, ct.Clock.Now(), 1, []byte("deadbeef"))
		addRunCL := func(trigger, owner string) *run.RunCL {
			id := len(rCLs) + 1
			rCL := &run.RunCL{
				ID:         common.CLID(id),
				Run:        datastore.MakeKey(ctx, run.RunKind, string(rid)),
				ExternalID: changelist.MustGobID(gerritHost, int64(id)),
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
			}
			rCL.ExternalID.MustCreateIfNotExists(ctx)
			cl, err := rCL.ExternalID.Load(ctx)
			So(err, ShouldBeNil)
			cl.Snapshot = rCL.Detail
			So(datastore.Put(ctx, cl), ShouldBeNil)

			rCLs = append(rCLs, rCL)
			return rCL
		}
		mustOK := func(m run.Mode) {
			res, err := CheckRunCreate(ctx, &cg, rCLs, m)
			So(err, ShouldBeNil)
			So(res.OK(), ShouldBeTrue)
		}
		mustFailWith := func(m run.Mode, rcl *run.RunCL, format string, args ...interface{}) {
			res, err := CheckRunCreate(ctx, &cg, rCLs, m)
			So(err, ShouldBeNil)
			So(res.OK(), ShouldBeFalse)
			So(res.Failure(rcl), ShouldContainSubstring, fmt.Sprintf(format, args...))
		}
		approveCL := func(rcl *run.RunCL) {
			cl, err := rcl.ExternalID.Load(ctx)
			So(err, ShouldBeNil)
			cl.Snapshot.GetGerrit().GetInfo().Submittable = true
			So(datastore.Put(ctx, cl), ShouldBeNil)
			rcl.Detail.GetGerrit().GetInfo().Submittable = true
		}
		setAllowOwner := func(action cfgpb.Verifiers_GerritCQAbility_CQAction) {
			cg.Content.Verifiers.GerritCqAbility.AllowOwnerIfSubmittable = action
		}

		Convey("mode == FullRun", func() {
			m := run.FullRun

			Convey("triggerer == owner", func() {
				owner := "o@example.org"
				rcl := addRunCL(owner, owner)

				Convey("triggerer is a committer", func() {
					addCommitter(owner)

					// Should succeed w/ approval.
					mustFailWith(m, rcl, noLGTM)
					approveCL(rcl)
					mustOK(m)
				})
				Convey("triggerer is a dry-runner", func() {
					addDryRunner(owner)

					// Dry-runner can trigger a full-run for own CL w/ approval.
					mustFailWith(m, rcl, noLGTM)
					approveCL(rcl)
					mustOK(m)
				})
				Convey("triggerer is neither dry-runner nor committer", func() {
					Convey("CL approved", func() {
						// Should fail, even if it was approved.
						approveCL(rcl)
						mustFailWith(m, rcl, "%q is not a committer", "user:"+owner)
						// unless AllowOwnerIfSubmittable == COMMIT
						setAllowOwner(cfgpb.Verifiers_GerritCQAbility_COMMIT)
						mustOK(m)
					})
					Convey("CL not approved", func() {
						// Should fail always.
						mustFailWith(m, rcl, "%q is not a committer", "user:"+owner)
						setAllowOwner(cfgpb.Verifiers_GerritCQAbility_COMMIT)
						mustFailWith(m, rcl, noLGTM)
					})
				})
			})

			Convey("triggerer != owner", func() {
				owner, triggerer := "o@exmaple.org", "t@example.org"
				rcl := addRunCL(triggerer, owner)

				Convey("triggerer is a committer", func() {
					addCommitter(triggerer)

					// Should succeed w/ approval.
					mustFailWith(m, rcl, noLGTM)
					approveCL(rcl)
					mustOK(m)
				})
				Convey("triggerer is a dry-runner", func() {
					addDryRunner(triggerer)

					// Dry-runner cannot trigger a full-run for someone else' CL,
					// w/ or w/o approval.
					mustFailWith(m, rcl, "neither the CL owner nor a committer")
					approveCL(rcl)
					mustFailWith(m, rcl, "neither the CL owner nor a committer")

					// AllowOwnerIfSubmittable doesn't change the decision, either.
					setAllowOwner(cfgpb.Verifiers_GerritCQAbility_COMMIT)
					mustFailWith(m, rcl, "neither the CL owner nor a committer")
				})
				Convey("triggerer is neither dry-runner nor committer", func() {
					// Should fail always.
					mustFailWith(m, rcl, "neither the CL owner nor a committer")
					approveCL(rcl)
					setAllowOwner(cfgpb.Verifiers_GerritCQAbility_COMMIT)
					mustFailWith(m, rcl, "neither the CL owner nor a committer")
				})
			})
		})

		Convey("mode == DryRun", func() {
			m := run.DryRun

			Convey("triggerer == owner", func() {
				owner := "o@example.org"
				rcl := addRunCL(owner, owner)

				Convey("triggerer is a committer", func() {
					// Committers can trigger a dry-run for someone else' CL
					// w/o approval.
					addCommitter(owner)
					mustOK(m)
				})
				Convey("triggerer is a dry-runner", func() {
					// Should succeed w/o approval.
					addDryRunner(owner)
					mustOK(m)
				})
				Convey("triggerer is neither dry-runner nor committer", func() {
					Convey("CL approved", func() {
						// Should fail, even if it was approved.
						approveCL(rcl)
						mustFailWith(m, rcl, "%q is not a dry-runner", "user:"+owner)
						// Unless AllowOwnerIfSubmittable == DRY_RUN
						setAllowOwner(cfgpb.Verifiers_GerritCQAbility_DRY_RUN)
						mustOK(m)
						// Or, COMMIT
						setAllowOwner(cfgpb.Verifiers_GerritCQAbility_COMMIT)
						mustOK(m)
					})
					Convey("CL not approved", func() {
						// Should fail always.
						mustFailWith(m, rcl, "%q is not a dry-runner", "user:"+owner)
						setAllowOwner(cfgpb.Verifiers_GerritCQAbility_COMMIT)
						mustFailWith(m, rcl, noLGTM)
					})
				})
			})

			Convey("triggerer != owner", func() {
				owner, triggerer := "o@exmaple.org", "t@example.org"
				rcl := addRunCL(triggerer, owner)

				Convey("triggerer is a committer", func() {
					addCommitter(triggerer)

					// Should suceed w/ or w/o approval.
					mustOK(m)
					approveCL(rcl)
					mustOK(m)
				})
				Convey("triggerer is a dry-runner", func() {
					addDryRunner(triggerer)

					// Only committers can trigger a dry-run for someone else' CL.
					mustFailWith(m, rcl, "neither the CL owner nor a committer")
					approveCL(rcl)
					mustFailWith(m, rcl, "neither the CL owner nor a committer")
					// AllowOwnerIfSubmittable doesn't change the decision, either.
					setAllowOwner(cfgpb.Verifiers_GerritCQAbility_COMMIT)
					mustFailWith(m, rcl, "neither the CL owner nor a committer")
					setAllowOwner(cfgpb.Verifiers_GerritCQAbility_DRY_RUN)
					mustFailWith(m, rcl, "neither the CL owner nor a committer")
				})
				Convey("triggerer is neither dry-runner nor committer", func() {
					// Only committers can trigger a dry-run for someone else' CL.
					mustFailWith(m, rcl, "neither the CL owner nor a committer")
					approveCL(rcl)
					mustFailWith(m, rcl, "neither the CL owner nor a committer")
					// AllowOwnerIfSubmittable doesn't change the decision, either.
					setAllowOwner(cfgpb.Verifiers_GerritCQAbility_COMMIT)
					mustFailWith(m, rcl, "neither the CL owner nor a committer")
					setAllowOwner(cfgpb.Verifiers_GerritCQAbility_DRY_RUN)
					mustFailWith(m, rcl, "neither the CL owner nor a committer")
				})
			})
		})

		Convey("multiple CLs", func() {
			owner := "o@example.org"
			rcl1 := addRunCL(owner, owner)
			rcl2 := addRunCL(owner, owner)
			setAllowOwner(cfgpb.Verifiers_GerritCQAbility_DRY_RUN)
			m := run.DryRun

			Convey("all CLs passed", func() {
				approveCL(rcl1)
				approveCL(rcl2)
				mustOK(m)
			})
			Convey("all CLs failed", func() {
				mustFailWith(m, rcl1, noLGTM)
				mustFailWith(m, rcl2, noLGTM)
			})
			Convey("Some CLs failed", func() {
				approveCL(rcl1)
				mustFailWith(m, rcl1, "CV cannot continue this run due to errors on the other CL(s)")
				mustFailWith(m, rcl2, noLGTM)
			})
		})

		Convey("uses the latest Snapshot", func() {
			// These are the scenarios where the Snapshot
			// in the RunCL is stale.
			m := run.DryRun
			owner := "o@example.org"
			setAllowOwner(cfgpb.Verifiers_GerritCQAbility_DRY_RUN)
			rcl := addRunCL(owner, owner)

			Convey("LGTM was removed after RunCL creation", func() {
				// The CL was approved at the time of the RunCL creation.
				approveCL(rcl)
				// and then the reviewer removed LGTM.
				cl, err := rcl.ExternalID.Load(ctx)
				So(err, ShouldBeNil)
				cl.Snapshot.GetGerrit().GetInfo().Submittable = false
				So(datastore.Put(ctx, cl), ShouldBeNil)
				// Now, the cached Snapshot in the RunCL is stale, and
				// it is still makred as LGTMed.
				So(rcl.Detail.GetGerrit().GetInfo().Submittable, ShouldBeTrue)

				// CheckRunCreate() should fail w/ LGTM, because it refreshes
				// the CL entity w/ the latest copy.
				mustFailWith(m, rcl, noLGTM)
			})

			Convey("LGTMed after RunCL creation", func() {
				// The cached Snapshot claims that it hasn't been approved.
				So(rcl.Detail.GetGerrit().GetInfo().Submittable, ShouldBeFalse)
				// and then the Gerrit CL got approved.
				cl, err := rcl.ExternalID.Load(ctx)
				So(err, ShouldBeNil)
				cl.Snapshot.GetGerrit().GetInfo().Submittable = true
				So(datastore.Put(ctx, cl), ShouldBeNil)

				// CheckRunCreate() should succeed.
				mustOK(m)
			})
		})
	})
}
