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

package longops

import (
	"context"
	"fmt"
	"testing"
	"time"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/clock/testclock"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/gae/service/datastore"
	"google.golang.org/protobuf/types/known/timestamppb"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/common/lease"
	"go.chromium.org/luci/cv/internal/configs/prjcfg/prjcfgtest"
	"go.chromium.org/luci/cv/internal/cvtesting"
	gf "go.chromium.org/luci/cv/internal/gerrit/gerritfake"
	"go.chromium.org/luci/cv/internal/gerrit/trigger"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/eventpb"

	. "github.com/smartystreets/goconvey/convey"
)

func TestCancelTriggers(t *testing.T) {
	t.Parallel()

	Convey("CancelTriggers works", t, func() {
		fc := testclock.NewFastClock(time.Now(), 1000)
		defer fc.Close()
		ct := cvtesting.Test{
			Clock: fc,
		}
		ctx, cancel := ct.SetUp()
		defer cancel()

		const (
			lProject = "infra"
			gHost    = "g-review.example.com"
		)
		runCreateTime := clock.Now(ctx)
		runID := common.MakeRunID(lProject, runCreateTime, 1, []byte("deadbeef"))

		cfg := cfgpb.Config{
			ConfigGroups: []*cfgpb.ConfigGroup{
				{Name: "test"},
			},
		}
		prjcfgtest.Create(ctx, lProject, &cfg)
		fh := &fakeCLUpdater{}

		initRunAndCLs := func(cis []*gerritpb.ChangeInfo) (*run.Run, common.CLIDs) {
			clids := make(common.CLIDs, len(cis))
			cls := make([]*changelist.CL, len(cis))
			runCLs := make([]*run.RunCL, len(cis))
			for i, ci := range cis {
				So(ci.GetNumber(), ShouldBeGreaterThan, 0)
				So(ci.GetNumber(), ShouldBeLessThan, 1000)
				t := trigger.Find(ci, cfg.GetConfigGroups()[0])
				So(t, ShouldNotBeNil)
				So(ct.GFake.Has(gHost, int(ci.GetNumber())), ShouldBeFalse)
				ct.GFake.AddFrom(gf.WithCIs(gHost, gf.ACLRestricted(lProject), ci))
				cl := changelist.MustGobID(gHost, ci.GetNumber()).MustCreateIfNotExists(ctx)
				cl.Snapshot = &changelist.Snapshot{
					Kind: &changelist.Snapshot_Gerrit{Gerrit: &changelist.Gerrit{
						Host: gHost,
						Info: ci,
					}},
					LuciProject:        lProject,
					ExternalUpdateTime: timestamppb.New(runCreateTime),
				}
				cl.EVersion++
				clids[i] = cl.ID
				runCLs[i] = &run.RunCL{
					ID:         cl.ID,
					ExternalID: cl.ExternalID,
					IndexedID:  cl.ID,
					Trigger:    t,
					Run:        datastore.MakeKey(ctx, run.RunKind, string(runID)),
					Detail:     cl.Snapshot,
				}
				cls[i] = cl
			}
			r := &run.Run{
				ID:            runID,
				Status:        run.Status_RUNNING,
				CLs:           clids,
				Mode:          run.DryRun,
				ConfigGroupID: prjcfgtest.MustExist(ctx, lProject).ConfigGroupIDs[0],
			}
			So(datastore.Put(ctx, r, cls, runCLs), ShouldBeNil)
			return r, clids
		}

		makeOp := func(r *run.Run) *CancelTriggersOp {
			reqs := make([]*run.OngoingLongOps_Op_TriggersCancellation_Request, len(r.CLs))
			for i, clid := range r.CLs {
				reqs[i] = &run.OngoingLongOps_Op_TriggersCancellation_Request{
					Clid:    int64(clid),
					Message: fmt.Sprintf("cancel message for CL %d", clid),
					Notify: []run.OngoingLongOps_Op_TriggersCancellation_Whom{
						run.OngoingLongOps_Op_TriggersCancellation_OWNER,
						run.OngoingLongOps_Op_TriggersCancellation_REVIEWERS,
					},
					AddToAttention: []run.OngoingLongOps_Op_TriggersCancellation_Whom{
						run.OngoingLongOps_Op_TriggersCancellation_OWNER,
						run.OngoingLongOps_Op_TriggersCancellation_VOTERS,
					},
					AddToAttentionReason: fmt.Sprintf("attention reason for CL %d", clid),
				}
			}

			return &CancelTriggersOp{
				Base: &Base{
					Op: &run.OngoingLongOps_Op{
						Deadline:        timestamppb.New(clock.Now(ctx).Add(10000 * time.Hour)), // infinite
						CancelRequested: false,
						Work: &run.OngoingLongOps_Op_CancelTriggers{
							CancelTriggers: &run.OngoingLongOps_Op_TriggersCancellation{
								Requests: reqs,
							},
						},
					},
					IsCancelRequested: func() bool { return false },
					Run:               r,
				},
				GFactory:  ct.GFactory(),
				CLUpdater: fh,
			}
		}

		for _, clCount := range []int{1, 200} {
			for _, concurrency := range []int{1, 8} {
				clCount, concurrency := clCount, concurrency
				Convey(fmt.Sprintf("Cancel %d CL with concurrency %d", clCount, concurrency), func() {
					cis := make([]*gerritpb.ChangeInfo, clCount)
					for i := range cis {
						cis[i] = gf.CI(i+1, gf.CQ(+1), gf.Updated(runCreateTime.Add(-1*time.Minute)))
					}
					r, _ := initRunAndCLs(cis)
					startTime := clock.Now(ctx)
					op := makeOp(r)
					op.CancelConcurrency = concurrency
					res, err := op.Do(ctx)
					So(err, ShouldBeNil)
					So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_SUCCEEDED)
					results := res.GetCancelTriggers().GetResults()
					So(results, ShouldHaveLength, clCount)
					processedCLIDs := make(common.CLIDsSet, clCount)
					for i, result := range results {
						So(processedCLIDs.HasI64(result.Id), ShouldBeFalse) // duplicate processing
						processedCLIDs.AddI64(result.Id)
						So(result.ExternalId, ShouldNotBeEmpty)
						So(result.GetSuccessInfo().GetCancelledAt().AsTime(), ShouldHappenOnOrAfter, startTime)
						if i > 0 && concurrency == 1 {
							// regress to cancel serially when concurrency is 1
							So(result.GetSuccessInfo().GetCancelledAt().AsTime(), ShouldHappenOnOrAfter, results[i-1].GetSuccessInfo().GetCancelledAt().AsTime())
						}
						host, changeID, err := changelist.ExternalID(result.ExternalId).ParseGobID()
						So(err, ShouldBeNil)
						So(host, ShouldEqual, gHost)
						changeInfo := ct.GFake.GetChange(gHost, int(changeID)).Info
						for _, v := range changeInfo.GetLabels()[trigger.CQLabelName].GetAll() {
							So(v.GetValue(), ShouldEqual, 0)
						}
						So(changeInfo, gf.ShouldLastMessageContain, fmt.Sprintf("cancel message for CL %d", result.Id))
					}
				})
			}
		}

		Convey("Retry on alreadyInLease failure", func() {
			// Creating changes from 1 to `clCount`, lease the CL if change number
			// is odd with lease duration == change number * time.Minute
			clCount := 10
			cis := make([]*gerritpb.ChangeInfo, clCount)
			for i := 1; i <= clCount; i++ {
				cis[i-1] = gf.CI(i, gf.CQ(+1), gf.Updated(runCreateTime.Add(-1*time.Minute)))
			}
			r, clids := initRunAndCLs(cis)
			for i, clid := range clids {
				if changeNum := cis[i].GetNumber(); changeNum%2 == 1 {
					_, _, err := lease.ApplyOnCL(ctx, clid, time.Duration(changeNum)*time.Minute, "FooBar")
					So(err, ShouldBeNil)
				}
			}
			startTime := clock.Now(ctx)
			op := makeOp(r)
			res, err := op.Do(ctx)
			So(err, ShouldBeNil)
			So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_SUCCEEDED)
			results := res.GetCancelTriggers().GetResults()
			So(results, ShouldHaveLength, len(cis))
			for i, result := range results {
				So(result.Id, ShouldEqual, clids[i])
				if changeNum := cis[i].GetNumber(); changeNum%2 == 1 {
					So(result.GetSuccessInfo().GetCancelledAt().AsTime(), ShouldHappenAfter, startTime.Add(time.Duration(changeNum)*time.Minute))
				} else {
					So(result.GetSuccessInfo().GetCancelledAt().AsTime(), ShouldHappenOnOrBetween, startTime, startTime.Add(30*time.Second))
					// 30s is for grace period
				}
				So(result.ExternalId, ShouldNotBeEmpty)
				host, changeID, err := changelist.ExternalID(result.ExternalId).ParseGobID()
				So(err, ShouldBeNil)
				So(host, ShouldEqual, gHost)
				changeInfo := ct.GFake.GetChange(gHost, int(changeID)).Info
				for _, v := range changeInfo.GetLabels()[trigger.CQLabelName].GetAll() {
					So(v.GetValue(), ShouldEqual, 0)
				}
				So(changeInfo, gf.ShouldLastMessageContain, fmt.Sprintf("cancel message for CL %d", result.Id))
			}
			So(fh.scheduled, ShouldBeEmpty)
		})

		// TODO(crbug/1199880): test can retry transient failure once Gerrit fake
		// gain the flakiness mode.

		Convey("Failed permanently for non-transient error", func() {
			cis := []*gerritpb.ChangeInfo{
				gf.CI(1, gf.CQ(+1), gf.Updated(runCreateTime.Add(-1*time.Minute))),
				gf.CI(2, gf.CQ(+1), gf.Updated(runCreateTime.Add(-1*time.Minute))),
			}
			r, clids := initRunAndCLs(cis)
			ct.GFake.MutateChange(gHost, 2, func(c *gf.Change) {
				c.ACLs = gf.ACLReadOnly(lProject) // can't mutate
			})
			op := makeOp(r)
			startTime := clock.Now(ctx)
			res, err := op.Do(ctx)
			So(err, ShouldNotBeNil)
			So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_FAILED)
			results := res.GetCancelTriggers().GetResults()
			So(results, ShouldHaveLength, len(cis))
			for _, result := range results {
				switch common.CLID(result.Id) {
				case clids[0]: // Change 1
					So(result.GetSuccessInfo().GetCancelledAt().AsTime(), ShouldHappenOnOrBetween, startTime, startTime.Add(10*time.Second))
				case clids[1]: // Change 2
					So(result.GetFailureInfo().GetFailureMessage(), ShouldNotBeEmpty)
				}
				So(result.ExternalId, ShouldNotBeEmpty)
			}
			So(fh.scheduled, ShouldResemble, common.CLIDs{clids[1]})
		})

		Convey("Doesn't obey long op cancellation", func() {
			ci := gf.CI(1, gf.CQ(+1), gf.Updated(runCreateTime.Add(-1*time.Minute)))
			cis := []*gerritpb.ChangeInfo{ci}
			r, clids := initRunAndCLs(cis)
			_, _, err := lease.ApplyOnCL(ctx, clids[0], 1*time.Minute, "FooBar")
			So(err, ShouldBeNil)
			op := makeOp(r)
			op.IsCancelRequested = func() bool { return true }
			res, err := op.Do(ctx)
			So(err, ShouldBeNil)
			So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_SUCCEEDED)
			results := res.GetCancelTriggers().GetResults()
			So(results, ShouldHaveLength, len(cis))
			for i, result := range results {
				So(result.Id, ShouldEqual, clids[i])
				So(result.ExternalId, ShouldNotBeEmpty)
				So(result.GetSuccessInfo().GetCancelledAt(), ShouldNotBeNil)
				host, changeID, err := changelist.ExternalID(result.ExternalId).ParseGobID()
				So(err, ShouldBeNil)
				So(host, ShouldEqual, gHost)
				changeInfo := ct.GFake.GetChange(gHost, int(changeID)).Info
				for _, v := range changeInfo.GetLabels()[trigger.CQLabelName].GetAll() {
					So(v.GetValue(), ShouldEqual, 0)
				}
				So(changeInfo, gf.ShouldLastMessageContain, fmt.Sprintf("cancel message for CL %d", result.Id))
			}
			So(fh.scheduled, ShouldBeEmpty)
		})
	})
}

type fakeCLUpdater struct {
	scheduled common.CLIDs
}

func (f *fakeCLUpdater) ScheduleBatch(ctx context.Context, luciProject string, cls []*changelist.CL) error {
	for _, cl := range cls {
		f.scheduled = append(f.scheduled, cl.ID)
	}
	return nil
}
