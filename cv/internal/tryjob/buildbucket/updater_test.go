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
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	. "go.chromium.org/luci/common/testing/assertions"

	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
)

func TestToTryjobStatusAndResult(t *testing.T) {
	Convey("ToTryjobStatusAndResult", t, func() {
		b := &bbpb.Build{}
		So(protojson.Unmarshal([]byte(`{
			"id": "8831742013603886929",
			"createTime": "2021-11-01T18:31:34Z",
			"updateTime": "2021-11-01T18:32:01Z",
			"status": "SUCCESS",
			"output": {
				"properties": {
					"$recipe_engine/cq/output": {
						"reuse": [
							{
								"modeRegexp": "FULL_RUN"
							}
						]
					}
				}
			}
		}`), b), ShouldBeNil)

		var status tryjob.Status
		var result *tryjob.Result
		var err error

		Convey("Invalid", func() {
			Convey("Bad Status", func() {
				b.Status = bbpb.Status_ENDED_MASK
				_, _, err := toTryjobStatusAndResult(b)
				So(err, ShouldErrLike, "unexpected buildbucket status")
			})
		})
		Convey("Valid", func() {
			Convey("Parses recipe output", func() {
				status, result, err = toTryjobStatusAndResult(b)
				So(result.Output.Reuse[0].ModeRegexp, ShouldEqual, "FULL_RUN")
			})
			// The output properties should not be required for correct parsing
			// of the status.
			b.Output.Properties.Reset()
			Convey("Finished", func() {
				Convey("Successful", func() {
					status, result, err = toTryjobStatusAndResult(b)
					So(result.Status, ShouldEqual, tryjob.Result_SUCCEEDED)
				})
				Convey("Failing", func() {
					Convey("Transient", func() {
						b.Status = bbpb.Status_INFRA_FAILURE
						status, result, err = toTryjobStatusAndResult(b)
						So(result.Status, ShouldEqual, tryjob.Result_FAILED_TRANSIENTLY)
					})
					Convey("Permanent", func() {
						b.Status = bbpb.Status_FAILURE
						status, result, err = toTryjobStatusAndResult(b)
						So(result.Status, ShouldEqual, tryjob.Result_FAILED_PERMANENTLY)
					})
				})
				So(status, ShouldEqual, tryjob.Status_ENDED)
			})
			Convey("Pending", func() {
				Convey("Scheduled", func() {
					b.Status = bbpb.Status_SCHEDULED
				})
				Convey("Running", func() {
					b.Status = bbpb.Status_STARTED
				})
				status, result, err = toTryjobStatusAndResult(b)
				So(status, ShouldEqual, tryjob.Status_TRIGGERED)
				So(result.Status, ShouldEqual, tryjob.Result_UNKNOWN)
			})
			Convey("Cancelled", func() {
				b.Status = bbpb.Status_CANCELED
				status, result, err = toTryjobStatusAndResult(b)
				So(status, ShouldEqual, tryjob.Status_ENDED)
				So(result.Status, ShouldEqual, tryjob.Result_CANCELLED)
			})
			So(err, ShouldBeNil)
			// Fields copied without change.
			So(result.CreateTime.Seconds, ShouldEqual, 1635791494)
			So(result.UpdateTime.Seconds, ShouldEqual, 1635791521)
			So(result.GetBuildbucket().Id, ShouldEqual, 8831742013603886929)
			So(result.GetBuildbucket().Status, ShouldEqual, b.Status)
		})

	})
}
