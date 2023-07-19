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

	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/gae/service/datastore"
	rdbpb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/tq/tqtesting"
)

func TestNotifier(t *testing.T) {

	Convey(`MarkInvocationSubmitted`, t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		ctl := gomock.NewController(t)
		defer ctl.Finish()

		mc := NewMockRecorderClient(ctl)
		ctx = context.WithValue(ctx, &mockRecorderClientKey, mc.Client)

		notifier := NewNotifier(ct.TQDispatcher)

		hostname := "some.resultdb.hostname"
		invocation := "invocations/build:12345"

		Convey(`Valid`, func() {
			mc.MarkInvocationSubmitted(&rdbpb.MarkInvocationSubmittedRequest{
				Invocation: invocation,
			}, nil)

			err := datastore.RunInTransaction(ctx, func(ctx context.Context) error {
				return notifier.Schedule(ctx, hostname, invocation)
			}, nil)
			So(err, ShouldBeNil)

			So(ct.TQ.Tasks(), ShouldHaveLength, 1)
			ct.TQ.Run(ctx, tqtesting.StopAfterTask(notifierTaskClass))
		})
	})
}
