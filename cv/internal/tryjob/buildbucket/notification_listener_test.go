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
	"strings"
	"sync"
	"testing"

	"cloud.google.com/go/pubsub"

	v1 "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/common/retry/transient"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
)

func TestGetBuildIDFromPubsubMessage(t *testing.T) {
	t.Parallel()
	Convey("works", t, func() {
		eid, err := getBuildIDFromPubsubMessage(context.TODO(), mockBuildNotification(123456789))
		So(err, ShouldBeNil)
		So(eid, ShouldEqual, tryjob.MustBuildbucketID("cr-buildbucket.appspot.com", 123456789))
	})
	Convey("no ID", t, func() {
		buildJSON, _ := json.Marshal(&v1.LegacyApiBuildResponseMessage{Build: &v1.LegacyApiCommonBuildMessage{}})
		message := &pubsub.Message{Data: []byte(base64.StdEncoding.EncodeToString(buildJSON))}
		eid, err := getBuildIDFromPubsubMessage(context.TODO(), message)
		So(err, ShouldBeError)
		So(eid, ShouldEqual, tryjob.ExternalID(""))

	})
	Convey("no Build", t, func() {
		buildJSON, _ := json.Marshal(&v1.LegacyApiBuildResponseMessage{})
		message := &pubsub.Message{Data: []byte(base64.StdEncoding.EncodeToString(buildJSON))}
		eid, err := getBuildIDFromPubsubMessage(context.TODO(), message)
		So(err, ShouldBeError)
		So(eid, ShouldEqual, tryjob.ExternalID(""))
	})
}

func TestProcessNotificationBatch(t *testing.T) {
	t.Parallel()
	Convey("with a mock updater", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()
		updater := &testUpdater{}
		pf := processNotificationBatch(updater)
		err := tryjob.TestPutMaps(ctx,
			[]tryjob.ExternalID{
				tryjob.MustBuildbucketID("cr-buildbucket.appspot.com", 200),
				tryjob.MustBuildbucketID("cr-buildbucket.appspot.com", 410),
				tryjob.MustBuildbucketID("cr-buildbucket.appspot.com", 429)},
			[]common.TryjobID{200, 410, 429})
		So(err, ShouldBeNil)
		Convey("Successful scheduling", func() {
			updater.results = []schedulingResult{}
			So(pf(ctx, []*pubsub.Message{mockBuildNotification(200)}), ShouldBeNil)
			So(updater.results, ShouldHaveLength, 1)
			So(updater.results[0], ShouldEqual, ok)
		})
		Convey("Permanent failure scheduling", func() {
			updater.results = []schedulingResult{}
			err := pf(ctx, []*pubsub.Message{mockBuildNotification(410)})
			So(err, ShouldBeError)
			So(transient.Tag.In(err), ShouldBeFalse)
			So(updater.results, ShouldHaveLength, 1)
			So(updater.results[0], ShouldEqual, perm)
		})
		Convey("Transient failure scheduling", func() {
			updater.results = []schedulingResult{}
			err := pf(ctx, []*pubsub.Message{mockBuildNotification(429)})
			So(err, ShouldBeError)
			So(transient.Tag.In(err), ShouldBeTrue)
			So(updater.results, ShouldHaveLength, 1)
			So(updater.results[0], ShouldEqual, trans)
		})
		Convey("Bad notification", func() {
			updater.results = []schedulingResult{}
			badNotification := mockBuildNotification(500)
			// Trim the first half of the data field, to make it unparseable.
			badNotification.Data = badNotification.Data[len(badNotification.Data)/2:]
			So(pf(ctx, []*pubsub.Message{badNotification}), ShouldBeError)
			So(updater.results, ShouldHaveLength, 0)
		})
		Convey("Notification for irrelevant build", func() {
			updater.results = []schedulingResult{}
			So(pf(ctx, []*pubsub.Message{mockBuildNotification(404)}), ShouldBeNil)
			So(updater.results, ShouldHaveLength, 0)
		})
		Convey("Big batch", func() {
			batchSize := 100
			startBuild := 1 // Skip build zero.
			notifications := make([]*pubsub.Message, 0, batchSize)
			eids := make([]tryjob.ExternalID, 0, batchSize)
			ids := make([]common.TryjobID, 0, batchSize)
			for i := startBuild; i < startBuild+batchSize; i++ {
				ids = append(ids, common.TryjobID(i))
				eids = append(eids, tryjob.MustBuildbucketID("cr-buildbucket.appspot.com", int64(i)))
				notifications = append(notifications, mockBuildNotification(int64(i)))
			}
			So(tryjob.TestPutMaps(ctx, eids, ids), ShouldBeNil)
			updater.results = []schedulingResult{}
			So(pf(ctx, notifications), ShouldBeNil)
			// expect `batchSize` zeroes indicating all schedulings were successful.
			So(updater.results, ShouldHaveLength, batchSize)
			So(updater.results, ShouldResemble, make([]schedulingResult, batchSize))
		})
	})
}

func mockBuildNotification(id int64) *pubsub.Message {
	buildJSON, _ := json.Marshal(buildMessage{Build: &v1.LegacyApiCommonBuildMessage{Id: id}, Hostname: "cr-buildbucket.appspot.com"})
	return &pubsub.Message{Data: []byte(base64.StdEncoding.EncodeToString(buildJSON))}
}

type schedulingResult int

var ok, perm, trans schedulingResult = 0, 1, 2

type testUpdater struct {
	mutex   sync.Mutex
	results []schedulingResult
}

func (tu *testUpdater) Schedule(ctx context.Context, _ common.TryjobID, eid tryjob.ExternalID) error {
	tu.mutex.Lock()
	defer tu.mutex.Unlock()
	switch {
	case strings.HasSuffix(string(eid), "429"):
		tu.results = append(tu.results, trans)
		return transient.Tag.Apply(errors.New("transient error"))
	case strings.HasSuffix(string(eid), "410"):
		tu.results = append(tu.results, perm)
		return errors.New("permanent error")
	}
	tu.results = append(tu.results, ok)
	return nil
}
