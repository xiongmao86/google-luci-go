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

package cancel

import (
	"context"
	"crypto/sha1"
	"fmt"
	"testing"
	"time"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestTaskHandler(t *testing.T) {
	Convey("handleTask", t, func() {
		Convey("panics", func() {
			c := &Cancellator{}
			ctx := context.Background()

			panicker := func() {
				_ = c.handleTask(ctx, &tryjob.CancelStaleTryjobsTask{
					Clid:                     42,
					PreviousMinEquivPatchset: 2,
					CurrentMinEquivPatchset:  2,
				})
			}
			So(panicker, ShouldPanicLike, "patchset numbers expected to increase")
		})
		Convey("works with", func() {
			cvt := &cvtesting.Test{}
			ctx, cancel := cvt.SetUp()
			defer cancel()
			c := NewCancellator(cvt.TQDispatcher)
			mb := &mockBackend{}
			c.RegisterBackend(mb)
			Convey("no tryjobs", func() {
				err := c.handleTask(ctx, &tryjob.CancelStaleTryjobsTask{
					Clid:                     100,
					PreviousMinEquivPatchset: 2,
					CurrentMinEquivPatchset:  5,
				})
				So(err, ShouldBeNil)
				So(mb.calledWith, ShouldHaveLength, 0)
			})
			Convey("all tryjobs ended", func() {
				tj1 := putTryjob(ctx, 200, 2, tryjob.Status_ENDED, 1)
				tj2 := putTryjob(ctx, 200, 2, tryjob.Status_ENDED, 2)
				err := c.handleTask(ctx, &tryjob.CancelStaleTryjobsTask{
					Clid:                     200,
					PreviousMinEquivPatchset: 2,
					CurrentMinEquivPatchset:  5,
				})
				So(err, ShouldBeNil)
				// Should not call backend.
				So(mb.calledWith, ShouldHaveLength, 0)

				So(datastore.Get(ctx, tj1, tj2), ShouldBeNil)
				// Should not modify entities.
				So(tj1.EVersion, ShouldEqual, 1)
				So(tj1.EVersion, ShouldEqual, 1)
			})
			Convey("some tryjobs ended, others cancellable", func() {
				tj11 := putTryjob(ctx, 300, 2, tryjob.Status_ENDED, 11)
				tj12 := putTryjob(ctx, 300, 2, tryjob.Status_TRIGGERED, 12)
				err := c.handleTask(ctx, &tryjob.CancelStaleTryjobsTask{
					Clid:                     300,
					PreviousMinEquivPatchset: 2,
					CurrentMinEquivPatchset:  5,
				})
				So(err, ShouldBeNil)
				// Shjould call backend once, with tj12.
				So(mb.calledWith, ShouldHaveLength, 1)
				So(mb.calledWith[0].ExternalID, ShouldEqual, tj12.ExternalID)

				So(datastore.Get(ctx, tj11, tj12), ShouldBeNil)
				// Should modify only tj12.
				So(tj11.EVersion, ShouldEqual, 1)
				So(tj12.EVersion, ShouldEqual, 2)
				So(tj12.Status, ShouldEqual, tryjob.Status_CANCELLED)
			})
			Convey("tryjob still watched", func() {
				tj21 := putTryjob(ctx, 400, 2, tryjob.Status_TRIGGERED, 21)
				addWatcher(ctx, tj21)
				err := c.handleTask(ctx, &tryjob.CancelStaleTryjobsTask{
					Clid:                     400,
					PreviousMinEquivPatchset: 2,
					CurrentMinEquivPatchset:  5,
				})
				So(err, ShouldBeNil)
				// Should not call backend.
				So(mb.calledWith, ShouldHaveLength, 0)

				So(datastore.Get(ctx, tj21), ShouldBeNil)
				// Should not modify the entity.
				So(tj21.EVersion, ShouldEqual, 2) // Bumped when adding the watcher
				So(tj21.Status, ShouldEqual, tryjob.Status_TRIGGERED)
			})
		})
	})
}

// putTryjob creates a mock Tryjob and its triggering Run.
//
// It must be called inside a Convey() context as it contains
// assertions.
func putTryjob(ctx context.Context, clid common.CLID, patchset int32, status tryjob.Status, cNumber int64) *tryjob.Tryjob {
	now := datastore.RoundTime(clock.Now(ctx).UTC())
	tjId := tryjob.MustBuildbucketID("test.com", cNumber)
	digest := mockDigest(string(tjId))
	var runStatus run.Status
	switch status {
	case tryjob.Status_ENDED:
		runStatus = run.Status_SUCCEEDED
	default:
		runStatus = run.Status_CANCELLED
	}
	r := &run.Run{
		ID:     common.MakeRunID("test", now, 1, digest),
		Status: runStatus,
	}
	So(datastore.Put(ctx, r), ShouldBeNil)
	tj := &tryjob.Tryjob{
		ExternalID:       tjId,
		CLPatchsets:      []tryjob.CLPatchset{tryjob.MakeCLPatchset(clid, patchset)},
		Status:           status,
		EVersion:         1,
		EntityCreateTime: now,
		EntityUpdateTime: now,
		TriggeredBy:      r.ID,
	}
	So(datastore.Put(ctx, tj), ShouldBeNil)
	return tj
}

// addWatcher creates an unfinished Run reusing the given Tryjob.
//
// It must be called inside a Convey() context as it contains
// assertions.
func addWatcher(ctx context.Context, tj *tryjob.Tryjob) {
	// Set the creation time to some time after the tryjob was last updated.
	now := tj.EntityUpdateTime.Add(time.Minute)
	// Vary digest by appending the time above.
	digest := mockDigest(fmt.Sprintf("%s%s", tj.ExternalID, now.Format(time.ANSIC)))
	r := &run.Run{
		ID:     common.MakeRunID("test", now, 1, digest),
		Status: run.Status_RUNNING,
	}
	So(datastore.Put(ctx, r), ShouldBeNil)
	tj.EVersion++
	tj.EntityUpdateTime = now
	tj.ReusedBy = append(tj.ReusedBy, r.ID)
	So(datastore.Put(ctx, tj), ShouldBeNil)
}

// mockDigest hashes a string.
func mockDigest(s string) []byte {
	h := sha1.New()
	h.Write([]byte(s))
	return h.Sum(nil)
}

type mockBackend struct {
	calledWith []*tryjob.Tryjob
}

func (mb *mockBackend) Kind() string {
	return "buildbucket"
}

func (mb *mockBackend) CancelTryjob(ctx context.Context, tj *tryjob.Tryjob) error {
	mb.calledWith = append(mb.calledWith, tj)
	return nil
}
