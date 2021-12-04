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

package buildbucket

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"cloud.google.com/go/pubsub"

	v1 "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/retry/transient"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
)

func TestGetBuildIDFromPubsubMessage(t *testing.T) {
	t.Parallel()
	Convey("works", t, func() {
		original := tryjob.MustBuildbucketID(SuccessHost, 123456789)
		extracted, err := getBuildIDFromPubsubMessage(context.TODO(), mockBuildNotification(original).GetData())
		So(err, ShouldBeNil)
		So(extracted, ShouldEqual, original)
	})
	Convey("no ID", t, func() {
		buildJSON, _ := json.Marshal(&v1.LegacyApiBuildResponseMessage{Build: &v1.LegacyApiCommonBuildMessage{}})
		message := &pubsub.Message{Data: []byte(base64.StdEncoding.EncodeToString(buildJSON))}
		eid, err := getBuildIDFromPubsubMessage(context.TODO(), message.Data)
		So(err, ShouldBeError)
		So(eid, ShouldEqual, tryjob.ExternalID(""))
	})
	Convey("no Build", t, func() {
		buildJSON, _ := json.Marshal(&v1.LegacyApiBuildResponseMessage{})
		message := &pubsub.Message{Data: []byte(base64.StdEncoding.EncodeToString(buildJSON))}
		eid, err := getBuildIDFromPubsubMessage(context.TODO(), message.Data)
		So(err, ShouldBeError)
		So(eid, ShouldEqual, tryjob.ExternalID(""))
	})
}

const (
	SuccessHost   = "cr-buildbucket.appspot.com"
	PermFailHost  = "perm-cr-buildbucket.appspot.com"
	TransFailHost = "trans-cr-buildbucket.appspot.com"
)

func TestProcessNotificationBatch(t *testing.T) {
	t.Parallel()
	Convey("test processNotificationsBatch", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		updater := &testUpdater{
			ok:    make(stringset.Set),
			trans: make(stringset.Set),
			perm:  make(stringset.Set),
		}

		Convey("Successful", func() {
			eid := tryjob.MustBuildbucketID(SuccessHost, 1)
			eid.MustCreateIfNotExists(ctx)
			n := mockBuildNotification(eid)
			So(processNotificationsBatch(ctx, updater, []notification{n}), ShouldBeNil)
			So(n.(*mockMessage).ackCount, ShouldEqual, 1)
			So(n.(*mockMessage).nackCount, ShouldEqual, 0)
			So(updater.ok, ShouldHaveLength, 1)
			So(updater.callCount, ShouldEqual, 1)
		})
		Convey("Irrelevant notification", func() {
			eid := tryjob.MustBuildbucketID(SuccessHost, 404)
			n := mockBuildNotification(eid)
			So(processNotificationsBatch(ctx, updater, []notification{n}), ShouldBeNil)
			So(n.(*mockMessage).ackCount, ShouldEqual, 1)
			So(n.(*mockMessage).nackCount, ShouldEqual, 0)
			So(updater.callCount, ShouldEqual, 0)
		})
		Convey("Unparseable", func() {
			var n notification = &mockMessage{data: []byte("Unparseable hot garbage.'}]\"")}
			So(processNotificationsBatch(ctx, updater, []notification{n}), ShouldBeError)
			So(n.(*mockMessage).ackCount, ShouldEqual, 1)
			So(n.(*mockMessage).nackCount, ShouldEqual, 0)
			So(updater.callCount, ShouldEqual, 0)
		})
		Convey("Transient failure", func() {
			eid := tryjob.MustBuildbucketID(TransFailHost, 1)
			eid.MustCreateIfNotExists(ctx)
			n := mockBuildNotification(eid)
			So(processNotificationsBatch(ctx, updater, []notification{n}), ShouldBeNil)
			So(n.(*mockMessage).ackCount, ShouldEqual, 0)
			So(n.(*mockMessage).nackCount, ShouldEqual, 1)
			So(updater.trans, ShouldHaveLength, 1)
			So(updater.callCount, ShouldEqual, 1)
		})
		Convey("Permanent failure", func() {
			eid := tryjob.MustBuildbucketID(PermFailHost, 1)
			eid.MustCreateIfNotExists(ctx)
			n := mockBuildNotification(eid)
			So(processNotificationsBatch(ctx, updater, []notification{n}), ShouldEqual, errPermanent)
			So(n.(*mockMessage).ackCount, ShouldEqual, 1)
			So(n.(*mockMessage).nackCount, ShouldEqual, 0)
			So(updater.perm, ShouldHaveLength, 1)
			So(updater.callCount, ShouldEqual, 1)
		})

		Convey("Big batch", func() {
			batchSize := int64(100)
			startBuild := int64(1000)
			notifications := make([]notification, 0, batchSize)
			expectedSuccessIds := make(stringset.Set)
			expectedPermFailIds := make(stringset.Set)
			expectedTransFailIds := make(stringset.Set)
			for i := startBuild; i < startBuild+batchSize; i++ {
				eid := tryjob.MustBuildbucketID(SuccessHost, i)
				switch i % 4 {
				case 0:
					_ = eid.MustCreateIfNotExists(ctx)
					expectedSuccessIds.Add(string(eid))
				case 1:
					eid = tryjob.MustBuildbucketID(TransFailHost, i)
					_ = eid.MustCreateIfNotExists(ctx)
					expectedTransFailIds.Add(string(eid))
				case 3:
					eid = tryjob.MustBuildbucketID(PermFailHost, i)
					_ = eid.MustCreateIfNotExists(ctx)
					expectedPermFailIds.Add(string(eid))
				default:
				}
				notifications = append(notifications, mockBuildNotification(eid))
			}
			So(processNotificationsBatch(ctx, updater, notifications), ShouldBeError)

			So(updater.ok.ToSortedSlice(), ShouldResemble, expectedSuccessIds.ToSortedSlice())
			So(updater.trans.ToSortedSlice(), ShouldResemble, expectedTransFailIds.ToSortedSlice())
			So(updater.perm.ToSortedSlice(), ShouldResemble, expectedPermFailIds.ToSortedSlice())

			var allAcks, allNacks int
			for _, n := range notifications {
				allAcks += n.(*mockMessage).ackCount
				allNacks += n.(*mockMessage).nackCount
			}
			So(allNacks, ShouldEqual, len(expectedTransFailIds))
			So(allAcks, ShouldEqual, len(notifications)-len(expectedTransFailIds))
		})
	})
}

func mockBuildNotification(eid tryjob.ExternalID) notification {
	host, id, _ := eid.ParseBuildbucketID()
	buildJSON, _ := json.Marshal(buildMessage{Build: &v1.LegacyApiCommonBuildMessage{Id: id}, Hostname: host})
	return &mockMessage{data: []byte(base64.StdEncoding.EncodeToString(buildJSON))}
}

type testUpdater struct {
	sync.Mutex
	trans, perm, ok stringset.Set
	callCount       int
}

// Schedule mocks tryjob.Schedule, and returns an error based on the host in
// the given ExternalID.
func (tu *testUpdater) Schedule(ctx context.Context, _ common.TryjobID, eid tryjob.ExternalID) error {
	tu.Lock()
	defer tu.Unlock()
	tu.callCount++
	switch host, _, err := eid.ParseBuildbucketID(); {
	case err != nil:
		panic(err)
	case host == TransFailHost:
		tu.trans.Add(string(eid))
		return errTransient
	case host == PermFailHost:
		tu.perm.Add(string(eid))
		return errPermanent
	}
	tu.ok.Add(string(eid))
	return nil
}

var (
	errTransient error = transient.Tag.Apply(errors.New("transient error"))
	errPermanent error = errors.New("permanent error")
)

type mockMessage struct {
	data      []byte
	ackCount  int
	nackCount int
}

func (mm *mockMessage) Ack() {
	mm.ackCount = 1
}
func (mm *mockMessage) Nack() {
	mm.nackCount = 1
}
func (mm *mockMessage) GetData() []byte {
	return mm.data
}
