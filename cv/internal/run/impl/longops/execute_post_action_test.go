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

package longops

import (
	"context"
	"fmt"
	"testing"
	"time"

	"go.chromium.org/luci/common/errors"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/gae/service/datastore"
	"google.golang.org/protobuf/types/known/timestamppb"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg/prjcfgtest"
	"go.chromium.org/luci/cv/internal/configs/validation"
	"go.chromium.org/luci/cv/internal/cvtesting"
	gf "go.chromium.org/luci/cv/internal/gerrit/gerritfake"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/eventpb"

	. "github.com/smartystreets/goconvey/convey"
)

func TestExecutePostActionOp(t *testing.T) {
	t.Parallel()

	Convey("Do", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		const (
			lProject = "chromeos"
			runID    = lProject + "/777-1-deadbeef"
			gHost    = "g-review.example.com"
			gChange1 = 111
			gChange2 = 222
		)

		cfg := cfgpb.Config{
			CqStatusHost: validation.CQStatusHostPublic,
			ConfigGroups: []*cfgpb.ConfigGroup{
				{Name: "test"},
			},
		}
		prjcfgtest.Create(ctx, lProject, &cfg)

		ensureCL := func(ci *gerritpb.ChangeInfo) (*changelist.CL, *run.RunCL) {
			if ct.GFake.Has(gHost, int(ci.GetNumber())) {
				ct.GFake.MutateChange(gHost, int(ci.GetNumber()), func(c *gf.Change) {
					c.Info = ci
				})
			} else {
				ct.GFake.AddFrom(gf.WithCIs(gHost, gf.ACLRestricted(lProject), ci))
			}
			cl := changelist.MustGobID(gHost, ci.GetNumber()).MustCreateIfNotExists(ctx)
			rcl := &run.RunCL{
				ID:         cl.ID,
				ExternalID: cl.ExternalID,
				IndexedID:  cl.ID,
				Run:        datastore.MakeKey(ctx, common.RunKind, string(runID)),
				Detail: &changelist.Snapshot{
					Kind: &changelist.Snapshot_Gerrit{Gerrit: &changelist.Gerrit{
						Host: gHost,
						Info: ci,
					}},
					ExternalUpdateTime: timestamppb.New(ct.Clock.Now()),
				},
			}
			cl.Snapshot = rcl.Detail
			cl.EVersion++
			So(datastore.Put(ctx, cl, rcl), ShouldBeNil)
			return cl, rcl
		}
		makeRunWithCLs := func(cis ...*gerritpb.ChangeInfo) *run.Run {
			if len(cis) == 0 {
				panic(fmt.Errorf("at least one CL required"))
			}
			r := &run.Run{
				ID:            runID,
				Status:        run.Status_SUCCEEDED,
				Mode:          run.FullRun,
				ConfigGroupID: prjcfgtest.MustExist(ctx, lProject).ConfigGroupIDs[0],
			}

			for _, ci := range cis {
				_, rcl := ensureCL(ci)
				r.CLs = append(r.CLs, rcl.ID)
			}
			So(datastore.Put(ctx, r), ShouldBeNil)
			return r
		}
		postActionCfg := &cfgpb.ConfigGroup_PostAction{
			Name: "vote verification labels",
			Action: &cfgpb.ConfigGroup_PostAction_VoteGerritLabels_{
				VoteGerritLabels: &cfgpb.ConfigGroup_PostAction_VoteGerritLabels{},
			},
		}
		configPostVote := func(n string, v int32) {
			postActionCfg.GetVoteGerritLabels().Votes = append(
				postActionCfg.GetVoteGerritLabels().Votes,
				&cfgpb.ConfigGroup_PostAction_VoteGerritLabels_Vote{Name: n, Value: v})
		}
		makeOp := func(r *run.Run) *ExecutePostActionOp {
			return &ExecutePostActionOp{
				Base: &Base{
					Op: &run.OngoingLongOps_Op{
						Deadline:        timestamppb.New(ct.Clock.Now().Add(time.Minute)),
						CancelRequested: false,
						Work: &run.OngoingLongOps_Op_ExecutePostAction{
							ExecutePostAction: &run.OngoingLongOps_Op_ExecutePostActionPayload{
								Action: postActionCfg,
							},
						},
					},
					IsCancelRequested: func() bool { return false },
					WaitCancelRequest: func() chan struct{} {
						return make(chan struct{})
					},
					Run: r,
				},
				GFactory: ct.GFactory(),
			}
		}
		voteMap := func(clNum int) map[string]int32 {
			ret := map[string]int32{}
			info := ct.GFake.GetChange(gHost, clNum).Info
			for n, l := range info.Labels {
				ret[n] = l.All[0].Value
			}
			return ret
		}

		configPostVote("label-1", 2)
		configPostVote("label-2", 0)
		op := makeOp(makeRunWithCLs(gf.CI(gChange1)))

		Convey("votes labels", func() {
			res, err := op.Do(ctx)
			So(err, ShouldBeNil)
			So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_SUCCEEDED)
			So(voteMap(gChange1), ShouldResemble, map[string]int32{
				"label-1": 2,
				"label-2": 0,
			})
		})

		Convey("status", func() {
			op := makeOp(makeRunWithCLs(gf.CI(gChange1)))
			waitCh := make(chan struct{})
			op.WaitCancelRequest = func() chan struct{} {
				return waitCh
			}
			do := func() (*eventpb.LongOpCompleted, error) {
				var err error
				var res *eventpb.LongOpCompleted
				doDone := make(chan struct{})
				go func() {
					res, err = op.Do(ctx)
					close(doDone)
				}()
				select {
				case <-doDone:
				case <-time.After(10 * time.Second):
					panic(fmt.Errorf("op.Do didn't end in 10 secs"))
				}
				return res, err
			}

			Convey("cancel requested before Do", func() {
				op.IsCancelRequested = func() bool { return true }
				res, err := do()
				So(err, ShouldBeNil)
				So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_CANCELLED)
			})
			Convey("while Do in progress", func() {
				waitCh := make(chan struct{})
				op.WaitCancelRequest = func() chan struct{} {
					return waitCh
				}

				// install testPreDo and then start op.Do().
				// op.Do() will be blocked just before the executor.
				preDoStarted := make(chan struct{})
				preDoDone := make(chan struct{})
				op.testPreDo = func() {
					close(preDoStarted)
					<-preDoDone
				}
				var err error
				var res *eventpb.LongOpCompleted
				doCtx, cancelDoCtx := context.WithCancel(ctx)
				doDone := make(chan struct{})
				go func() {
					res, err = op.Do(doCtx)
					close(doDone)
				}()

				// wait until testPreDo start.
				select {
				case <-preDoStarted:
				case <-time.After(10 * time.Second):
					panic(fmt.Errorf("preDo didn't start in 10 secs"))
				}

				var expected eventpb.LongOpCompleted_Status
				Convey("cancel op", func() {
					// cancel the request. The op status should be CANCELLED.
					op.IsCancelRequested = func() bool { return true }
					close(waitCh)
					expected = eventpb.LongOpCompleted_CANCELLED
				})
				Convey("cancel the op context (deadline exceeded)", func() {
					// cancel the context. The op status should be EXPIRED.
					cancelDoCtx()
					expected = eventpb.LongOpCompleted_EXPIRED
				})

				// close preDoDone to resume the execution. The executor should
				// return the expected status.
				close(preDoDone)
				select {
				case <-doDone:
				case <-time.After(10 * time.Second):
					panic(fmt.Errorf("op.Do didn't end in 10 secs"))
				}
				So(err, ShouldNotBeNil)
				So(errors.Unwrap(err.(errors.MultiError).First()), ShouldEqual, context.Canceled)
				So(res.GetStatus(), ShouldEqual, expected)
			})
		})
	})
}
