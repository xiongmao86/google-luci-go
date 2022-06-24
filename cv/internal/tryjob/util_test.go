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

package tryjob

import (
	"context"
	"testing"

	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/cvtesting"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestSaveTryjobs(t *testing.T) {
	t.Parallel()

	Convey("SaveTryjobs works", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()
		const bbHost = "buildbucket.example.com"
		now := ct.Clock.Now().UTC()

		Convey("Create new", func() {
			eid := MustBuildbucketID(bbHost, 10)
			tj := &Tryjob{
				ExternalID:       eid,
				EVersion:         1,
				EntityCreateTime: now,
				EntityUpdateTime: now,
			}
			So(datastore.RunInTransaction(ctx, func(ctx context.Context) error {
				return SaveTryjobs(ctx, []*Tryjob{tj})
			}, nil), ShouldBeNil)

			tj, err := eid.Load(ctx)
			So(err, ShouldBeNil)
			So(tj, ShouldNotBeNil)
		})

		Convey("Update existing", func() {
			eid := MustBuildbucketID(bbHost, 10)
			tj := eid.MustCreateIfNotExists(ctx)
			oldEVersion := tj.EVersion
			tj.EVersion = oldEVersion + 1
			So(datastore.RunInTransaction(ctx, func(ctx context.Context) error {
				return SaveTryjobs(ctx, []*Tryjob{tj})
			}, nil), ShouldBeNil)
			tj, err := eid.Load(ctx)
			So(err, ShouldBeNil)
			So(tj.EVersion, ShouldEqual, oldEVersion+1)
		})

		Convey("Mix", func() {
			eid1 := MustBuildbucketID(bbHost, 1)
			tj1 := &Tryjob{
				ExternalID:       eid1,
				EVersion:         1,
				EntityCreateTime: now,
				EntityUpdateTime: now,
			}
			eid2 := MustBuildbucketID(bbHost, 2)
			tj2 := eid2.MustCreateIfNotExists(ctx)
			tj2.EVersion = tj2.EVersion + 1
			So(datastore.RunInTransaction(ctx, func(ctx context.Context) error {
				return SaveTryjobs(ctx, []*Tryjob{tj1, tj2})
			}, nil), ShouldBeNil)
			tryjobs, err := ResolveToTryjobs(ctx, eid1, eid2)
			So(err, ShouldBeNil)
			So(tryjobs[0].ID, ShouldNotEqual, 0)
			So(tryjobs[1].ID, ShouldEqual, tj2.ID)
		})

		Convey("Error when creating new tryjob that its external ID already exists", func() {
			eid := MustBuildbucketID(bbHost, 10)
			internalID := eid.MustCreateIfNotExists(ctx).ID
			tj := &Tryjob{
				ExternalID:       eid,
				EVersion:         1,
				EntityCreateTime: now,
				EntityUpdateTime: now,
			}
			So(datastore.RunInTransaction(ctx, func(ctx context.Context) error {
				return SaveTryjobs(ctx, []*Tryjob{tj})
			}, nil), ShouldErrLike, "has already mapped to internal id")
			So(MustResolve(ctx, eid)[0], ShouldEqual, internalID)
		})
	})
}
