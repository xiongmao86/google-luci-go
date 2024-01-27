// Copyright 2024 The LUCI Authors.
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

package retention

import (
	"testing"

	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/run"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestScheduleWipeoutCLs(t *testing.T) {
	t.Parallel()

	Convey("Wipeout CL", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp(t)
		defer cancel()

		cl := changelist.MustGobID("example.com", 1111).MustCreateIfNotExists(ctx)
		ct.Clock.Add(2 * retentionPeriod) // make cl eligible for wipeout

		Convey("Can wipeout CL", func() {
			So(wipeoutCL(ctx, cl.ID), ShouldBeNil)
			So(datastore.Get(ctx, &changelist.CL{ID: cl.ID}), ShouldErrLike, datastore.ErrNoSuchEntity)
		})

		Convey("Don't wipeout CL", func() {
			Convey("When a run is referencing this CL", func() {
				r := &run.Run{
					ID:  common.MakeRunID("infra", ct.Clock.Now(), 1, []byte("deadbeef")),
					CLs: common.CLIDs{cl.ID},
				}
				rcl := &run.RunCL{
					ID:         1,
					Run:        datastore.KeyForObj(ctx, r),
					IndexedID:  cl.ID,
					ExternalID: cl.ExternalID,
				}
				So(datastore.Put(ctx, r, rcl), ShouldBeNil)
				So(wipeoutCL(ctx, cl.ID), ShouldBeNil)
				So(datastore.Get(ctx, &changelist.CL{ID: cl.ID}), ShouldBeNil)
			})

			Convey("When CL doesn't exist", func() {
				So(wipeoutCL(ctx, cl.ID+1), ShouldBeNil)
			})

			Convey("When CL is still in retention period", func() {
				currentCL := changelist.MustGobID("example.com", 222).MustCreateIfNotExists(ctx)
				So(wipeoutCL(ctx, currentCL.ID), ShouldBeNil)
				So(datastore.Get(ctx, &changelist.CL{ID: currentCL.ID}), ShouldBeNil)
			})
		})
	})
}
