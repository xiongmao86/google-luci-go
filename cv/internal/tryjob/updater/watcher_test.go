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

package updater

import (
	"sort"
	"sync"
	"testing"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestWatcher(t *testing.T) {
	t.Parallel()
	Convey("test watcher", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()
		tjms := []*tryjobMap{
			{ExternalID: tryjob.ExternalID("mock/1"), InternalID: 1},
			{ExternalID: tryjob.ExternalID("mock/2"), InternalID: 2},
			{ExternalID: tryjob.ExternalID("mock/3"), InternalID: 3},
		}
		So(datastore.Put(ctx, tjms), ShouldBeNil)

		Convey("getTryjobMaps", func() {

			Convey("No matching entities", func() {

				Convey("Out of one", func() {
					nots := []*TryjobNotification{
						{ExternalID: "mock/4"},
					}
					tjms, errs := getTryjobMaps(ctx, nots)
					So(tjms, ShouldHaveLength, 1)
					So(errs, ShouldResemble, errors.NewMultiError(datastore.ErrNoSuchEntity))
				})

				Convey("Out of three", func() {
					nots := []*TryjobNotification{
						{ExternalID: "mock/4"},
						{ExternalID: "mock/5"},
						{ExternalID: "mock/6"},
					}
					tjms, errs := getTryjobMaps(ctx, nots)
					So(tjms, ShouldHaveLength, 3)
					So(errs, ShouldResemble, errors.NewMultiError(datastore.ErrNoSuchEntity, datastore.ErrNoSuchEntity, datastore.ErrNoSuchEntity))
				})
			})

			Convey("With matching entities", func() {

				Convey("one out of one", func() {
					nots := []*TryjobNotification{
						{ExternalID: "mock/1"},
					}
					tjms, errs := getTryjobMaps(ctx, nots)
					So(tjms, ShouldHaveLength, 1)
					So(errs, ShouldHaveLength, 1)
					So(tjms[0].InternalID, ShouldEqual, 1)
					So(errs[0], ShouldBeNil)
				})

				Convey("two out of three", func() {
					nots := []*TryjobNotification{
						{ExternalID: "mock/2"},
						{ExternalID: "mock/3"},
						{ExternalID: "mock/4"},
					}
					tjms, errs := getTryjobMaps(ctx, nots)
					So(tjms, ShouldHaveLength, 3)
					So(tjms[0].InternalID, ShouldEqual, 2)
					So(tjms[1].InternalID, ShouldEqual, 3)
					So(tjms[2].InternalID, ShouldEqual, 0)
					So(errs, ShouldResemble, errors.NewMultiError(nil, nil, datastore.ErrNoSuchEntity))
				})
			})
		})

		Convey("setInternalIDs", func() {
			var fourDismissed bool
			nots := []*TryjobNotification{
				{ExternalID: "mock/2"},
				{ExternalID: "mock/3"},
				{ExternalID: "mock/4",
					Dismiss: func() {
						fourDismissed = true
					},
				},
			}
			setInternalIDS(ctx, nots)
			So(nots[0].internalID, ShouldEqual, 2)
			So(nots[1].internalID, ShouldEqual, 3)
			So(nots[2].internalID, ShouldEqual, 0)
			So(fourDismissed, ShouldBeTrue)
		})

		Convey("ScheduleUpdates", func() {
			Register(ct.TQDispatcher)
			dismissed := sync.Map{}

			nots := []*TryjobNotification{
				{ExternalID: "mock/2", Dismiss: func() {
					dismissed.Store("mock/2", true)
				}},
				{ExternalID: "mock/3", Dismiss: func() {
					dismissed.Store("mock/3", true)
				}},
				{ExternalID: "mock/4", Dismiss: func() {
					dismissed.Store("mock/4", true)
				}},
			}
			So(ScheduleUpdates(ctx, nots, ct.TQDispatcher), ShouldBeNil)
			_, two := dismissed.Load("mock/2")
			_, three := dismissed.Load("mock/3")
			_, four := dismissed.Load("mock/4")
			So(two, ShouldBeTrue)
			So(three, ShouldBeTrue)
			So(four, ShouldBeTrue)
			So(len(ct.TQ.Tasks()), ShouldEqual, 2)
			payloads := ct.TQ.Tasks().Payloads()
			sort.Slice(payloads, func(i, j int) bool {
				return payloads[i].(*tryjob.UpdateTryjobTask).TryjobId < payloads[j].(*tryjob.UpdateTryjobTask).TryjobId
			})
			So(payloads, ShouldResembleProto, []*tryjob.UpdateTryjobTask{
				{ExternalId: "mock/2", TryjobId: 2},
				{ExternalId: "mock/3", TryjobId: 3},
			})
		})
	})
}
