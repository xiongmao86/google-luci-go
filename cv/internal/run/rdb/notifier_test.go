// Copyright 2023 The LUCI Authors.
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

package rdb

import (
	"context"
	"testing"

	"github.com/golang/mock/gomock"
	. "github.com/smartystreets/goconvey/convey"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"

	rdbpb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/tq/tqtesting"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/gae/service/datastore"
)

func TestNotifyResultDB(t *testing.T) {
	t.Parallel()

	Convey(`Notifying ResultDB Works`, t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		ctl := gomock.NewController(t)
		defer ctl.Finish()
		// MockedClient's context adds the mock recorder client in testutils.
		mc := NewMockedClient(ctx, ctl)
		rc, err := NewClient(mc.Ctx, "rdbhost")
		So(err, ShouldBeNil)

		notifier := NewNotifier(ct.TQDispatcher, rc)

		epoch := ct.Clock.Now().UTC()
		const (
			lProject = "infra"
			bbHost   = "cr-buildbucket.appspot.com"

			gBuildID1 = 100001
		)

		plainBuilder := &buildbucketpb.BuilderID{
			Project: lProject,
			Bucket:  "try",
			Builder: "plain",
		}

		createTestProjectCfg(mc.Ctx, plainBuilder, lProject, epoch)
		runID := common.MakeRunID(lProject, epoch, 1, []byte("aaa"))

		cl, err := createTestCL(mc.Ctx, runID, lProject, epoch)
		So(err, ShouldBeNil)

		_, err = createTestRun(mc.Ctx, plainBuilder, runID, lProject, bbHost, epoch, cl.ID, gBuildID1)
		So(err, ShouldBeNil)

		Convey(`ResultDB called`, func() {
			err = datastore.RunInTransaction(mc.Ctx, func(tCtx context.Context) error {
				return notifier.Schedule(tCtx, runID)
			}, nil)

			So(err, ShouldBeNil)

			mc.MarkInvocationSubmitted(&rdbpb.MarkInvocationSubmittedRequest{
				Invocation: "invocations/build-100001",
			}, nil)

			ct.TQ.Run(mc.Ctx, tqtesting.StopAfterTask("rdb-notifier"))
		})
	})
}
