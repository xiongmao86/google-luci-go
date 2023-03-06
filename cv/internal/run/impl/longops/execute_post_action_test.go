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
	"errors"
	"fmt"
	"testing"
	"time"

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
	//. "go.chromium.org/luci/common/testing/assertions"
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

		Convey("votes labels", func() {
			return
			configPostVote("label-1", 2)
			configPostVote("label-2", 0)

			Convey("adds new labels", func() {
				op := makeOp(makeRunWithCLs(gf.CI(gChange1)))
				res, err := op.Do(ctx)
				So(err, ShouldBeNil)
				So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_SUCCEEDED)
				So(voteMap(gChange1), ShouldResemble, map[string]int32{
					"label-1": 2,
					"label-2": 0,
				})
			})

			Convey("leaves other labels as they are", func() {
				op := makeOp(makeRunWithCLs(gf.CI(gChange1, gf.Vote("Commit-Queue", 1))))
				res, err := op.Do(ctx)
				So(err, ShouldBeNil)
				So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_SUCCEEDED)
				So(voteMap(gChange1), ShouldResemble, map[string]int32{
					"Commit-Queue": 1,
					"label-1":      2,
					"label-2":      0,
				})
			})

			Convey("overrides the values if a given label already exists", func() {
				op := makeOp(makeRunWithCLs(gf.CI(gChange1, gf.Vote("label-1", -1))))
				res, err := op.Do(ctx)
				So(err, ShouldBeNil)
				So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_SUCCEEDED)
				So(voteMap(gChange1), ShouldResemble, map[string]int32{
					"label-1": 2,
					"label-2": 0,
				})
			})
		})

		Convey("cancel requested", func() {
			configPostVote("label-1", 2)
			op := makeOp(makeRunWithCLs(gf.CI(gChange1)))

			Convey("before op.Do()", func() {
				return
				op.IsCancelRequested = func() bool { return true }
				res, err := op.Do(ctx)
				So(err, ShouldBeNil)
				So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_CANCELLED)
			})
			Convey("while op.Do() in progress", func() {
				prepStarted := make(chan struct{})
				prepDoneRequested := make(chan struct{})
				op.testPrepCb = func() {
					close(prepStarted)
					<-prepDoneRequested
				}
				waitCh := make(chan struct{})
				op.WaitCancelRequest = func() chan struct{} {
					return waitCh
				}

				var err error
				var res *eventpb.LongOpCompleted
				doDone := make(chan struct{})
				go func() {
					res, err = op.Do(ctx)
					close(doDone)
				}()

				// wait until testPrepCb() starts to prevent the next
				// statements from being executed even before the above
				// go-routine with Do starts.
				select {
				case <-prepStarted:
				case <-time.After(10 * time.Second):
					panic(fmt.Errorf("testPrepCb didn't start in 10 secs"))
				}

				// Close waitCh so that the goroutine would
				// close the execution context.
				op.IsCancelRequested = func() bool { return true }
				close(waitCh)
				// 2) close preCh so that it would spawn the goroutine
				// and run parallel.WorkPool wit the handler.
				close(prepDoneRequested)

				// wait until op.Do() returns. It should be terminated
				// with cancelled.
				select {
				case <-doDone:
				case <-time.After(10 * time.Second):
					panic(fmt.Errorf("op.Do didn't terminate in 10 secs"))
				}
				So(errors.Unwrap(err), ShouldEqual, context.Canceled)
				So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_CANCELLED)
			})

		})
	})
}
