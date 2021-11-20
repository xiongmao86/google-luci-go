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
	"testing"

	"cloud.google.com/go/pubsub"

	v1 "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"

	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
)

func mockBuildNotification(id int64) *pubsub.Message {
	buildJSON, _ := json.Marshal(buildMessage{Build: &v1.LegacyApiCommonBuildMessage{Id: id}, Hostname: "cr-buildbucket.appspot.com"})
	return &pubsub.Message{Data: []byte(base64.StdEncoding.EncodeToString(buildJSON))}
}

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
