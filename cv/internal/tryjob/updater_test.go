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

package tryjob

import (
	"context"
	"testing"
	"time"

	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq/tqtesting"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/cvtesting"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

type mockRNCall struct {
	run  common.RunID
	evts *TryjobUpdatedEvents
}

type mockRN struct {
	calls []*mockRNCall
}

func (r *mockRN) NotifyTryjobsUpdated(ctx context.Context, run common.RunID, evts *TryjobUpdatedEvents) {
	r.calls = append(r.calls, &mockRNCall{run, evts})
}

type returnValues struct {
	s   Status
	r   *Result
	err error
}
type mockBackend struct {
	calls   []*Tryjob
	returns []*returnValues
}

func (b *mockBackend) Update(ctx context.Context, saved *Tryjob) (Status, *Result, error) {
	b.calls = append(b.calls, saved)
	var ret *returnValues
	switch len(b.returns) {
	case 0:
		return 0, nil, nil
	case 1:
		ret = b.returns[0]
	default:
		ret = b.returns[0]
		b.returns = b.returns[1:]
	}
	return ret.s, ret.r, ret.err
}

func (b *mockBackend) Kind() string {
	return "buildbucket"
}

func TestHandleTask(t *testing.T) {
	Convey("HandleTryjobUpdateTask", t, func() {
		ct := cvtesting.Test{}
		ctx, clean := ct.SetUp()
		defer clean()

		rn := &mockRN{}
		mb := &mockBackend{}
		updater := NewUpdater(ct.TQDispatcher, rn)
		updater.RegisterBackend(mb)

		runID := common.MakeRunID("test", ct.Clock.Now(), 1, []byte{0, 10})
		runID2 := common.MakeRunID("test", ct.Clock.Now().Add(time.Second), 1, []byte{0, 11})
		tj1 := MustBuildbucketID("cr-buildbucket.example.com", 1).MustCreateIfNotExists(ctx)
		tj2 := MustBuildbucketID("cr-buildbucket.example.com", 2).MustCreateIfNotExists(ctx)
		tj3 := MustBuildbucketID("cr-buildbucket.example.com", 3).MustCreateIfNotExists(ctx)
		tj1.TriggeredBy = runID
		tj1.ReusedBy = common.RunIDs{runID2}
		tj2.TriggeredBy = runID
		So(datastore.Put(ctx, tj1, tj2, tj3), ShouldBeNil)
		So(datastore.Delete(ctx, tj3), ShouldBeNil)

		Convey("update two tryjobs", func() {
			mb.returns = append(mb.returns,
				&returnValues{Status_TRIGGERED, nil, nil},
				&returnValues{Status_ENDED, &Result{Status: Result_FAILED_PERMANENTLY}, nil},
			)
			// Test both internal and external IDs
			So(updater.Schedule(ctx, tj1.ID, ""), ShouldBeNil)
			So(updater.Schedule(ctx, 0, tj2.ExternalID), ShouldBeNil)
			// By default runs tasks serially, this allows us to use indices
			// of rn.calls[] in the checks below.
			ct.TQ.Run(ctx, tqtesting.StopWhenDrained())
			So(ct.SucceededTQTasks.Payloads(), ShouldHaveLength, 2)
			So(rn.calls, ShouldHaveLength, 3)
			// Check the notifier was called thrice.
			// Triggering run.
			So(rn.calls[0].run, ShouldEqual, runID)
			So(rn.calls[0].evts.Events[0].TryjobId, ShouldEqual, tj1.ID)
			// Reusing run.
			So(rn.calls[1].run, ShouldEqual, runID2)
			So(rn.calls[1].evts.Events[0].TryjobId, ShouldEqual, tj1.ID)
			// Triggering run
			So(rn.calls[2].run, ShouldEqual, runID)
			So(rn.calls[2].evts.Events[0].TryjobId, ShouldEqual, tj2.ID)

			// reload, tryjobs, check they were updated
			tj1 = MustBuildbucketID("cr-buildbucket.example.com", 1).MustCreateIfNotExists(ctx)
			So(tj1.Status, ShouldEqual, Status_TRIGGERED)
			tj2 = MustBuildbucketID("cr-buildbucket.example.com", 2).MustCreateIfNotExists(ctx)
			So(tj2.Status, ShouldEqual, Status_ENDED)
			So(tj2.Result.Status, ShouldEqual, Result_FAILED_PERMANENTLY)

			// Reset accumulators.
			rn.calls = nil
			ct.SucceededTQTasks = nil
			// Now update the 'triggred' task to 'succeeded'.
			mb.returns = []*returnValues{{Status_ENDED, &Result{Status: Result_SUCCEEDED}, nil}}
			// Simulated duplicate updates.
			So(updater.Schedule(ctx, tj1.ID, ""), ShouldBeNil)
			So(updater.Schedule(ctx, tj1.ID, ""), ShouldBeNil)
			So(updater.Schedule(ctx, tj1.ID, ""), ShouldBeNil)
			ct.TQ.Run(ctx, tqtesting.StopWhenDrained())
			So(ct.SucceededTQTasks.Payloads(), ShouldHaveLength, 3)

			// Since the updates are duplicates, only the first one should have
			// resulted in run notifications (one for each run).
			So(rn.calls, ShouldHaveLength, 2)
			// Triggering run.
			So(rn.calls[0].run, ShouldEqual, runID)
			So(rn.calls[0].evts.Events[0].TryjobId, ShouldEqual, tj1.ID)
			// Reusing run.
			So(rn.calls[1].run, ShouldEqual, runID2)
			So(rn.calls[1].evts.Events[0].TryjobId, ShouldEqual, tj1.ID)

			// Reload entity and verify status and result were updated.
			tj1 = MustBuildbucketID("cr-buildbucket.example.com", 1).MustCreateIfNotExists(ctx)
			So(tj1.Status, ShouldEqual, Status_ENDED)
			So(tj1.Result.Status, ShouldEqual, Result_SUCCEEDED)
		})
		Convey("update a tryjob with an id that doesn't exist", func() {
			So(updater.Schedule(ctx, tj3.ID, ""), ShouldBeNil)
			ct.TQ.Run(ctx, tqtesting.StopWhenDrained())
			So(ct.SucceededTQTasks.Payloads(), ShouldHaveLength, 1)
			So(rn.calls, ShouldHaveLength, 0)
		})
		Convey("update a tryjob with an external id that doesn't exist", func() {
			So(updater.Schedule(ctx, 0, MustBuildbucketID("does-not-exist.example.com", 1)), ShouldBeNil)
			ct.TQ.Run(ctx, tqtesting.StopWhenDrained())
			So(ct.SucceededTQTasks.Payloads(), ShouldHaveLength, 1)
			So(rn.calls, ShouldHaveLength, 0)
		})
		Convey("update a tryjob with neither internal nor external id", func() {
			So(updater.Schedule(ctx, 0, ""), ShouldErrLike, "IDs must be given")
			ct.TQ.Run(ctx, tqtesting.StopWhenDrained())
			So(ct.SucceededTQTasks.Payloads(), ShouldHaveLength, 0)
			So(rn.calls, ShouldHaveLength, 0)
		})
		Convey("update a tryjob with mismatching internal and external ids", func() {
			So(updater.Schedule(ctx, tj2.ID, MustBuildbucketID("cr-buildbucket.example.com", 1)), ShouldBeNil)
			ct.TQ.Run(ctx, tqtesting.StopWhenDrained())
			So(ct.SucceededTQTasks.Payloads(), ShouldHaveLength, 1)
			So(rn.calls, ShouldHaveLength, 0)
		})
	})
}
