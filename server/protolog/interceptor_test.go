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

	"google.golang.org/protobuf/types/known/fieldmaskpb"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/logging/memlogger"
	"go.chromium.org/luci/common/testing/truth/check"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestLog(t *testing.T) {
	t.Parallel()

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
			{Level: logging.Warning, Msg: "in request: *buildbucketpb.GetBuildRequest.fields: deprecated", CallDepth: 2},
		}))
	})

}
