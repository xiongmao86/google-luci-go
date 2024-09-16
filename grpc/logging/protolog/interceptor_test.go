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

package protolog

import (
	"context"
	"testing"
	"time"

	"golang.org/x/time/rate"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/logging/memlogger"
	"go.chromium.org/luci/common/testing/truth/check"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestLog(t *testing.T) {
	t.Run(`nonsense`, func(t *testing.T) {
		t.Parallel()
		ctx := memlogger.Use(context.Background())
		ml := logging.Get(ctx).(*memlogger.MemLogger)

		log(ctx, "I am not a proto message")

		check.Loosely(t, ml.Messages(), should.BeEmpty)
	})

	t.Run(`nothing set`, func(t *testing.T) {
		t.Parallel()
		ctx := memlogger.Use(context.Background())
		ml := logging.Get(ctx).(*memlogger.MemLogger)

		log(ctx, &buildbucketpb.GetBuildRequest{
			Id: 123445,
		})

		check.Loosely(t, ml.Messages(), should.BeEmpty)
	})

	t.Run(`deprecated field set`, func(t *testing.T) {
		t.Parallel()
		ctx := memlogger.Use(context.Background())
		ml := logging.Get(ctx).(*memlogger.MemLogger)

		log(ctx, &buildbucketpb.GetBuildRequest{
			Id: 123445,
			Fields: &fieldmaskpb.FieldMask{
				Paths: []string{"a", "b"},
			},
		})

		check.Loosely(t, ml.Messages(), should.Match([]memlogger.LogEntry{
			{Level: logging.Warning, Msg: "grpc/protolog: in request *buildbucketpb.GetBuildRequest for anonymous:anonymous:", CallDepth: 2},
			{Level: logging.Warning, Msg: "|| .fields: deprecated", CallDepth: 2},
		}))
	})
}

func TestLimit(t *testing.T) {
	var origRate rate.Limit

	func() {
		throttleMu.Lock()
		defer throttleMu.Unlock()

		throttle = map[throttleKey]*throttleEntry{}
		origRate = throttleRate
		throttleRate = rate.Every(time.Second)
	}()

	defer func() {
		throttleMu.Lock()
		defer throttleMu.Unlock()

		throttle = map[throttleKey]*throttleEntry{}
		throttleRate = origRate
	}()

	ctx := memlogger.Use(context.Background())
	ml := logging.Get(ctx).(*memlogger.MemLogger)

	req := &buildbucketpb.GetBuildRequest{
		Fields: &fieldmaskpb.FieldMask{
			Paths: []string{"merp"},
		},
	}

	start := time.Now()
	for range 200 {
		log(ctx, req)
	}
	elapsed := time.Since(start)
	t.Log("elapsed: ", elapsed)

	if elapsed > time.Second {
		t.Skip("skipping to avoid possible flake")
	}

	check.Loosely(t, ml.Messages(), should.Match([]memlogger.LogEntry{
		{Level: logging.Warning, Msg: "grpc/protolog: in request *buildbucketpb.GetBuildRequest for anonymous:anonymous:", CallDepth: 2},
		{Level: logging.Warning, Msg: "|| .fields: deprecated", CallDepth: 2},
	}))
	ml.Reset()

	toSleep := (time.Second - elapsed) + (20 * time.Millisecond)
	t.Log("toSleep: ", toSleep)
	time.Sleep(toSleep)

	log(ctx, req)
	check.Loosely(t, ml.Messages(), should.Match([]memlogger.LogEntry{
		{Level: logging.Warning, Msg: "grpc/protolog: in request *buildbucketpb.GetBuildRequest for anonymous:anonymous (throttle ignored 199 similar events for this user):", CallDepth: 2},
		{Level: logging.Warning, Msg: "|| .fields: deprecated", CallDepth: 2},
	}))
}
