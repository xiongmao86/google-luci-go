// Copyright 2020 The LUCI Authors.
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

package common

import (
	"context"
	"testing"
	"time"

	"go.chromium.org/luci/buildbucket"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/buildbucket/appengine/internal/buildtoken"
	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"
	"google.golang.org/grpc/metadata"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/common/clock/testclock"
)

func TestValidateBuildToken(t *testing.T) {
	t.Parallel()

	Convey("validateBuildToken", t, func() {
		ctx := memory.Use(context.Background())
		ctx, _ = testclock.UseTime(ctx, time.Unix(1444945245, 0))
		ctx = InstallTestSecret(ctx)

		tk1, _ := buildtoken.GenerateToken(ctx, 1, pb.TokenBody_BUILD)
		tk2, _ := buildtoken.GenerateToken(ctx, 2, pb.TokenBody_BUILD)
		build := &model.Build{
			ID: 1,
			Proto: &pb.Build{
				Id: 1,
				Builder: &pb.BuilderID{
					Project: "project",
					Bucket:  "bucket",
					Builder: "builder",
				},
				Status: pb.Status_STARTED,
			},
			UpdateToken: tk1,
		}
		So(datastore.Put(ctx, build), ShouldBeNil)

		Convey("Works", func() {
			ctx = metadata.NewIncomingContext(ctx, metadata.Pairs(buildbucket.BuildbucketTokenHeader, tk1))
			_, err := ValidateToken(ctx, 1, pb.TokenBody_BUILD)
			So(err, ShouldBeNil)
		})

		Convey("Fails", func() {
			Convey("if unmatched", func() {
				ctx = metadata.NewIncomingContext(ctx, metadata.Pairs(buildbucket.BuildbucketTokenHeader, tk2))
				_, err := ValidateToken(ctx, 1, pb.TokenBody_BUILD)
				So(err, ShouldNotBeNil)
			})
			Convey("if missing", func() {
				_, err := ValidateToken(ctx, 1, pb.TokenBody_BUILD)
				So(err, ShouldNotBeNil)
			})
		})
	})
}

func TestValidateBuildTaskToken(t *testing.T) {
	t.Parallel()

	Convey("validateBuildTaskToken", t, func() {
		ctx := memory.Use(context.Background())
		ctx, _ = testclock.UseTime(ctx, time.Unix(1444945245, 0))
		ctx = InstallTestSecret(ctx)

		tk1, err := buildtoken.GenerateToken(ctx, 1, pb.TokenBody_TASK)
		So(err, ShouldBeNil)
		tk2, err := buildtoken.GenerateToken(ctx, 2, pb.TokenBody_TASK)
		So(err, ShouldBeNil)

		build := &model.Build{
			ID: 1,
			Proto: &pb.Build{
				Id: 1,
				Builder: &pb.BuilderID{
					Project: "project",
					Bucket:  "bucket",
					Builder: "builder",
				},
				Status: pb.Status_STARTED,
			},
		}
		So(datastore.Put(ctx, build), ShouldBeNil)

		Convey("Works", func() {
			ctx = metadata.NewIncomingContext(ctx, metadata.Pairs(buildbucket.BuildbucketTokenHeader, tk1))
			_, err := ValidateToken(ctx, 1, pb.TokenBody_TASK)
			So(err, ShouldBeNil)
		})

		Convey("Fails", func() {
			Convey("if unmatched", func() {
				ctx = metadata.NewIncomingContext(ctx, metadata.Pairs(buildbucket.BuildbucketTokenHeader, tk2))
				_, err := ValidateToken(ctx, 1, pb.TokenBody_TASK)
				So(err, ShouldNotBeNil)
			})
			Convey("if missing", func() {
				_, err := ValidateToken(ctx, 1, pb.TokenBody_TASK)
				So(err, ShouldNotBeNil)
			})
			Convey("if wrong purpose", func() {
				_, err := ValidateToken(ctx, 1, pb.TokenBody_BUILD)
				So(err, ShouldNotBeNil)
			})
		})
	})
}
