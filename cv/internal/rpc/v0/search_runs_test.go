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

package rpc

import (
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/grpcutil"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	apiv0pb "go.chromium.org/luci/cv/api/v0"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg/prjcfgtest"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/run"

	. "github.com/smartystreets/goconvey/convey"
)

func TestSearchRuns(t *testing.T) {
	t.Parallel()

	Convey("SearchRuns", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		rs := RunsServer{}

		prjcfgtest.Create(ctx, "prj", &cfgpb.Config{
			// TODO(crbug/1233963): remove once non-legacy ACLs are implemented.
			CqStatusHost: "chromium-cq-status.appspot.com",
			ConfigGroups: []*cfgpb.ConfigGroup{{
				Name: "first",
			}},
		})

		ctx = auth.WithState(ctx, &authtest.FakeState{
			Identity:       "user:admin@example.com",
			IdentityGroups: []string{allowGroup},
		})

		Convey("without access", func() {
			ctx = auth.WithState(ctx, &authtest.FakeState{
				Identity: "anonymous:anonymous",
			})
			_, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{Project: "prj"},
			})
			So(grpcutil.Code(err), ShouldEqual, codes.PermissionDenied)
		})

		Convey("with no predicate", func() {
			_, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{})
			So(grpcutil.Code(err), ShouldEqual, codes.InvalidArgument)

			_, err = rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{PageSize: 50})
			So(grpcutil.Code(err), ShouldEqual, codes.InvalidArgument)
		})

		Convey("with a page size that is too large", func() {
			_, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{PageSize: maxPageSize + 1})
			So(grpcutil.Code(err), ShouldEqual, codes.InvalidArgument)
		})

		Convey("with no project", func() {
			_, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{},
			})
			So(grpcutil.Code(err), ShouldEqual, codes.InvalidArgument)
		})

		Convey("with nonexistent project", func() {
			_, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{Project: "bogus"},
			})
			So(grpcutil.Code(err), ShouldEqual, codes.NotFound)
		})

		Convey("with no runs", func() {
			resp, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{Project: "prj"},
			})
			So(err, ShouldBeNil)
			So(resp.Runs, ShouldBeEmpty)
			So(resp.NextPageToken, ShouldEqual, "")
		})

		// Add example data: Run 1 with 1 CL, Run 2 with 2 CLs.
		gHost := "r-review.example.com"
		cl1 := changelist.MustGobID(gHost, 1).MustCreateIfNotExists(ctx)
		cl2 := changelist.MustGobID(gHost, 2).MustCreateIfNotExists(ctx)
		cl3 := changelist.MustGobID(gHost, 3).MustCreateIfNotExists(ctx)
		epoch := testclock.TestRecentTimeUTC.Truncate(time.Millisecond)
		rid1 := common.RunID("prj/1-cafecafe")
		rid2 := common.RunID("prj/2-ba5eba11")
		r1 := &run.Run{
			ID:         rid1,
			Status:     run.Status_SUCCEEDED,
			CreateTime: epoch,
			StartTime:  epoch.Add(time.Second),
			UpdateTime: epoch.Add(time.Minute),
			EndTime:    epoch.Add(time.Hour),
			Owner:      "user:foo@example.org",
			CLs:        common.MakeCLIDs(int64(cl1.ID)),
		}
		r2 := &run.Run{
			ID:         rid2,
			Status:     run.Status_SUCCEEDED,
			CreateTime: epoch,
			StartTime:  epoch.Add(time.Second),
			UpdateTime: epoch.Add(time.Minute),
			EndTime:    epoch.Add(time.Hour),
			Owner:      "user:foo@example.org",
			CLs:        common.MakeCLIDs(int64(cl2.ID), int64(cl3.ID)),
		}
		So(datastore.Put(
			ctx,
			&run.RunCL{
				Run: datastore.MakeKey(ctx, run.RunKind, string(rid1)),
				ID:  cl1.ID, IndexedID: cl1.ID,
				ExternalID: cl1.ExternalID,
				Detail: &changelist.Snapshot{
					Patchset: 39,
				},
			},
			&run.RunCL{
				Run: datastore.MakeKey(ctx, run.RunKind, string(rid2)),
				ID:  cl2.ID, IndexedID: cl2.ID,
				ExternalID: cl2.ExternalID,
				Detail: &changelist.Snapshot{
					Patchset: 40,
				},
			},
			&run.RunCL{
				Run: datastore.MakeKey(ctx, run.RunKind, string(rid2)),
				ID:  cl3.ID, IndexedID: cl3.ID,
				ExternalID: cl3.ExternalID,
				Detail: &changelist.Snapshot{
					Patchset: 41,
				},
			},
		), ShouldBeNil)

		Convey("with matching Runs", func() {
			So(datastore.Put(ctx, r1), ShouldBeNil)
			So(datastore.Put(ctx, r2), ShouldBeNil)
			resp, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{Project: "prj"},
			})

			So(err, ShouldBeNil)
			So(len(resp.Runs), ShouldEqual, 2)
			So(resp.NextPageToken, ShouldEqual, "")
		})

		Convey("paging", func() {
			// First request, first page.
			So(datastore.Put(ctx, r1), ShouldBeNil)
			So(datastore.Put(ctx, r2), ShouldBeNil)
			resp, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{Project: "prj"},
				PageSize:  1,
			})
			So(err, ShouldBeNil)
			So(len(resp.Runs), ShouldEqual, 1)
			So(resp.NextPageToken, ShouldNotEqual, "")
			pageToken := resp.NextPageToken

			// Second request, second page.
			resp, err = rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{Project: "prj"},
				PageSize:  1,
				PageToken: pageToken,
			})
			So(err, ShouldBeNil)
			So(len(resp.Runs), ShouldEqual, 1)
			So(resp.NextPageToken, ShouldNotEqual, "")
			pageToken = resp.NextPageToken

			// Third request, no more results.
			resp, err = rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{Project: "prj"},
				PageSize:  1,
				PageToken: pageToken,
			})
			So(err, ShouldBeNil)
			So(resp.Runs, ShouldBeEmpty)
			So(resp.NextPageToken, ShouldEqual, "")
		})
	})
}
