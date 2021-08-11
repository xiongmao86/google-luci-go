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

package pubsub

import (
	"context"
	"testing"
	"time"

	"go.chromium.org/luci/gae/service/datastore"

	commonpb "go.chromium.org/luci/cv/api/common/v1"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/run"

	. "github.com/smartystreets/goconvey/convey"
	//. "go.chromium.org/luci/common/testing/assertions"
)

func TestExportRunToBQ(t *testing.T) {
	t.Parallel()

	Convey("Publisher", t, func() {
		ct := cvtesting.Test{AppID: "cv"}
		ctx, cancel := ct.SetUp()
		defer cancel()

		publisher := NewPublisher(ct.TQDispatcher)

		// Set up datastore by putting a sample Run + RunCLs.
		epoch := ct.Clock.Now().UTC()
		runID := common.MakeRunID("lproject", epoch, 1, []byte("aaa"))
		r := run.Run{
			ID:            runID,
			Status:        commonpb.Run_SUCCEEDED,
			ConfigGroupID: "sha256:deadbeefdeadbeef/cgroup",
			CreateTime:    epoch,
			StartTime:     epoch.Add(time.Minute * 2),
			EndTime:       epoch.Add(time.Minute * 25),
			CLs:           common.CLIDs{1},
			Submission:    nil,
			Mode:          run.DryRun,
		}

		Convey("RunEnded", func() {
			// A RunEnded task must be scheduled in a transaction.
			runEnded := func() error {
				return datastore.RunInTransaction(ctx, func(tCtx context.Context) error {
					return publisher.RunEnded(tCtx, &r)
				}, nil)
			}

			So(runEnded(), ShouldBeNil)
			// TODO(ddoman): examine the enqueued payload.
		})
	})
}
