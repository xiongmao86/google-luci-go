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

package poller

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"math"
	"testing"
	"time"

	"cloud.google.com/go/pubsub"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/tryjob"
	"go.chromium.org/luci/server/tq"

	. "github.com/smartystreets/goconvey/convey"
)

type mockReceiver struct {
	delay time.Duration
	curr  int64
	stop  int64
}

func (mr *mockReceiver) Receive(ctx context.Context, f func(context.Context, *pubsub.Message)) error {
	for {
		mr.curr++
		if mr.stop != 0 && mr.curr > mr.stop {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(mr.delay):
		}
		bm := &buildMessage{Build: &buildbucket.LegacyApiCommonBuildMessage{Id: mr.curr}}
		j, _ := json.Marshal(bm)
		b64 := make([]byte, base64.StdEncoding.EncodedLen(len(j)))
		base64.StdEncoding.Encode(b64, j)

		f(ctx, &pubsub.Message{Data: b64})
	}
}

func mockRegister(tqd *tq.Dispatcher) {
	tqd.RegisterTaskClass(tq.TaskClass{
		ID:           "update-tryjobs-task",
		Prototype:    &tryjob.UpdateTryjobsTask{},
		Kind:         tq.FollowsContext,
		Queue:        "update-tryjobs-task",
		Quiet:        true,
		QuietOnError: true,
		Handler:      func(ctx context.Context, payload proto.Message) error { return nil },
	})
}

func TestPoller(t *testing.T) {
	t.Parallel()

	Convey("poller works", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		mockRegister(ct.TQDispatcher)

		p := pollerDefaults()
		p.r = &mockReceiver{
			stop: 100,
		}
		p.survivalFactor = math.MaxInt32
		p.isRelevant = func(c context.Context, i int64) (bool, error) { return true, nil }
		p.tqd = ct.TQDispatcher

		i, err := p.poll(ctx)
		So(err, ShouldBeNil)
		So(i, ShouldEqual, 100)
		So(ct.TQ.Tasks(), ShouldHaveLength, 5)
	})
}
