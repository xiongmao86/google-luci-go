// Copyright 2022 The LUCI Authors.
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

package testutil

import (
	"context"

	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"

	. "github.com/smartystreets/goconvey/convey"
)

// Builder saves a *model.Builder to datastore for test usage.
func Builder(ctx context.Context, project, bucket, builder string) {
	So(datastore.Put(ctx, &model.Builder{
		Parent: model.BucketKey(ctx, project, bucket),
		ID:     builder,
		Config: &pb.BuilderConfig{
			Name: builder,
		},
	}), ShouldBeNil)
}

// Bucket saves a *model.Bucket to datastore for test usage.
func Bucket(ctx context.Context, project, bucket string, cfg *pb.Bucket) {
	if cfg == nil {
		cfg = &pb.Bucket{}
	}
	if cfg.Name == "" {
		cfg.Name = bucket
	}
	So(datastore.Put(ctx, &model.Bucket{
		Parent: model.ProjectKey(ctx, project),
		ID:     bucket,
		Proto:  cfg,
	}), ShouldBeNil)
}
