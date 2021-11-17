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
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		startTime := clock.Now(ctx)
		const (
			lProject = "infra"
			gHost    = "g-review.example.com"
		)
		runID := common.MakeRunID(lProject, startTime, 1, []byte("deadbeef"))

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
					ExternalUpdateTime: timestamppb.New(startTime),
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
						Deadline:        timestamppb.New(startTime.Add(10000 * time.Hour)),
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
			Convey(fmt.Sprintf("Cancel %d CL", clCount), func() {
				cis := make([]*gerritpb.ChangeInfo, clCount)
				for i := range cis {
					cis[i] = gf.CI(i+1, gf.CQ(+1), gf.Updated(startTime.Add(-1*time.Minute)))
				}
				r, _ := initRunAndCLs(cis)
				op := makeOp(r)
				res, err := op.Do(ctx)
				So(err, ShouldBeNil)
				So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_SUCCEEDED)
				results := res.GetCancelTriggers().GetResults()
				So(results, ShouldHaveLength, clCount)
				processedCLIDs := make(common.CLIDsSet, clCount)
				for _, result := range results {
					So(processedCLIDs.HasI64(result.Id), ShouldBeFalse) // duplicate processing
					processedCLIDs.AddI64(result.Id)
					So(result.ExternalId, ShouldNotBeEmpty)
					So(result.CancelledAt.AsTime(), ShouldHappenOnOrAfter, startTime)
					So(result.FailureMessage, ShouldBeEmpty)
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

		Convey("Retry on alreadyInLease failure", func() {
			cis := []*gerritpb.ChangeInfo{
				gf.CI(1, gf.CQ(+1), gf.Updated(startTime.Add(-1*time.Minute))),
				gf.CI(2, gf.CQ(+1), gf.Updated(startTime.Add(-1*time.Minute))),
				gf.CI(3, gf.CQ(+1), gf.Updated(startTime.Add(-1*time.Minute))),
				gf.CI(4, gf.CQ(+1), gf.Updated(startTime.Add(-1*time.Minute))),
			}
			r, clids := initRunAndCLs(cis)
			clid1, clid2, clid3, clid4 := clids[0], clids[1], clids[2], clids[3]
			// 1,3 will be successfully cancelled
			// 2 is in lease and lease expires after 2 min.
			// 4 is in lease and lease expires after 8 min.
			_, _, err := lease.ApplyOnCL(ctx, clid2, 2*time.Minute, "FooBar")
			So(err, ShouldBeNil)
			_, _, err = lease.ApplyOnCL(ctx, clid4, 8*time.Minute, "FooBar")
			So(err, ShouldBeNil)
			op := makeOp(r)
			op.CancelConcurrency = 1
			op.onNextItemNotReady = func(ctx context.Context, nextItem *cancelItem) {
				// advance the time when there's item waiting
				if nextItem != nil {
					ct.Clock.Add(100 * time.Millisecond)
				}
			}
			res, err := op.Do(ctx)
			So(err, ShouldBeNil)
			So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_SUCCEEDED)
			results := res.GetCancelTriggers().GetResults()
			So(results, ShouldHaveLength, len(cis))
			for i, result := range results {
				So(result.Id, ShouldEqual, clids[i])
				switch common.CLID(result.Id) {
				case clid1, clid3:
					So(result.CancelledAt.AsTime(), ShouldHappenOnOrBetween, startTime, startTime.Add(1*time.Second))
					// 1s is for grace period in case Gerrit fake inject some latency.
				case clid2:
					So(result.CancelledAt.AsTime(), ShouldHappenAfter, startTime.Add(2*time.Minute))
				case clid4:
					So(result.CancelledAt.AsTime(), ShouldHappenAfter, startTime.Add(8*time.Minute))
				}
				So(result.ExternalId, ShouldNotBeEmpty)
				So(result.FailureMessage, ShouldBeEmpty)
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
				gf.CI(1, gf.CQ(+1), gf.Updated(startTime.Add(-1*time.Minute))),
				gf.CI(2, gf.CQ(+1), gf.Updated(startTime.Add(-1*time.Minute))),
			}
			r, clids := initRunAndCLs(cis)
			ct.GFake.MutateChange(gHost, 2, func(c *gf.Change) {
				c.ACLs = gf.ACLReadOnly(lProject) // can't mutate
			})
			op := makeOp(r)
			op.onNextItemNotReady = func(ctx context.Context, nextItem *cancelItem) {
				if nextItem != nil {
					panic(fmt.Errorf("no retry should happen, got CL %d", clids[nextItem.index]))
				}
			}
			res, err := op.Do(ctx)
			So(err, ShouldNotBeNil)
			So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_FAILED)
			results := res.GetCancelTriggers().GetResults()
			So(results, ShouldHaveLength, len(cis))
			for _, result := range results {
				switch common.CLID(result.Id) {
				case clids[0]: // Change 1
					So(result.CancelledAt.AsTime(), ShouldHappenOnOrBetween, startTime, startTime.Add(10*time.Second))
					So(result.FailureMessage, ShouldBeEmpty)
				case clids[1]: // Change 2
					So(result.CancelledAt, ShouldBeNil)
					So(result.FailureMessage, ShouldNotBeEmpty)
				}
				So(result.ExternalId, ShouldNotBeEmpty)
			}
			So(fh.scheduled, ShouldResemble, common.CLIDs{clids[1]})
		})

		Convey("Doesn't obey long op cancellation", func() {
			cis := []*gerritpb.ChangeInfo{
				gf.CI(1, gf.CQ(+1), gf.Updated(startTime.Add(-1*time.Minute))),
				gf.CI(2, gf.CQ(+1), gf.Updated(startTime.Add(-1*time.Minute))),
			}
			r, clids := initRunAndCLs(cis)
			_, _, err := lease.ApplyOnCL(ctx, clids[1], 2*time.Minute, "FooBar")
			So(err, ShouldBeNil)
			op := makeOp(r)
			op.CancelConcurrency = 1
			op.onNextItemNotReady = func(ctx context.Context, nextItem *cancelItem) {
				// advance the time when there's item waiting
				if nextItem != nil {
					ct.Clock.Add(100 * time.Millisecond)
					// when there's item waiting, request cancellation of long ops.
					op.IsCancelRequested = func() bool { return true }
				}
			}
			res, err := op.Do(ctx)
			So(err, ShouldBeNil)
			So(res.GetStatus(), ShouldEqual, eventpb.LongOpCompleted_SUCCEEDED)
			results := res.GetCancelTriggers().GetResults()
			So(results, ShouldHaveLength, len(cis))
			for i, result := range results {
				So(result.Id, ShouldEqual, clids[i])
				So(result.ExternalId, ShouldNotBeEmpty)
				So(result.CancelledAt, ShouldNotBeNil)
				So(result.FailureMessage, ShouldBeEmpty)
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
