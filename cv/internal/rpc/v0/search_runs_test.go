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
	"google.golang.org/protobuf/types/known/timestamppb"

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
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestSearchRuns(t *testing.T) {
	t.Parallel()

	Convey("SearchRuns", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		rs := RunsServer{}
		projectName := "prj"

		prjcfgtest.Create(ctx, projectName, &cfgpb.Config{
			// TODO(crbug/1233963): remove once non-legacy ACLs are implemented.
			CqStatusHost: "chromium-cq-status.appspot.com",
			ConfigGroups: []*cfgpb.ConfigGroup{{Name: "first"}},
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
				Predicate: &apiv0pb.RunPredicate{Project: projectName},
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
				Predicate: &apiv0pb.RunPredicate{Project: projectName},
			})
			So(err, ShouldBeNil)
			So(resp.Runs, ShouldBeEmpty)
			So(resp.NextPageToken, ShouldEqual, "")
		})

		// Add example data for tests below.
		gHost := "r-review.example.com"
		cl1 := changelist.MustGobID(gHost, 1).MustCreateIfNotExists(ctx)
		cl2 := changelist.MustGobID(gHost, 2).MustCreateIfNotExists(ctx)
		cl3 := changelist.MustGobID(gHost, 3).MustCreateIfNotExists(ctx)
		epoch := testclock.TestRecentTimeUTC.Truncate(time.Millisecond)
		rid1 := common.RunID(projectName + "/1-cafecafe")
		rid2 := common.RunID(projectName + "/2-ba5eba11")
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

		// Put example RunCLs in datastore.
		So(datastore.Put(
			ctx,
			&run.RunCL{
				Run:        datastore.MakeKey(ctx, run.RunKind, string(rid1)),
				ID:         cl1.ID,
				IndexedID:  cl1.ID,
				ExternalID: cl1.ExternalID,
				Detail:     &changelist.Snapshot{Patchset: 5},
			},
			&run.RunCL{
				Run:        datastore.MakeKey(ctx, run.RunKind, string(rid2)),
				ID:         cl2.ID,
				IndexedID:  cl2.ID,
				ExternalID: cl2.ExternalID,
				Detail:     &changelist.Snapshot{Patchset: 7},
			},
			&run.RunCL{
				Run:        datastore.MakeKey(ctx, run.RunKind, string(rid2)),
				ID:         cl3.ID,
				IndexedID:  cl3.ID,
				ExternalID: cl3.ExternalID,
				Detail:     &changelist.Snapshot{Patchset: 7},
			},
		), ShouldBeNil)

		Convey("with matching Runs, project-only predicate", func() {
			So(datastore.Put(ctx, r1), ShouldBeNil)
			So(datastore.Put(ctx, r2), ShouldBeNil)
			resp, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{Project: projectName},
			})

			So(err, ShouldBeNil)
			So(len(resp.Runs), ShouldEqual, 2)
			So(resp.NextPageToken, ShouldEqual, "")
		})

		Convey("paging, project-only predicate", func() {
			So(datastore.Put(ctx, r1), ShouldBeNil)
			So(datastore.Put(ctx, r2), ShouldBeNil)

			// First request, first page.
			resp, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{Project: projectName},
				PageSize:  1,
			})
			So(err, ShouldBeNil)
			So(len(resp.Runs), ShouldEqual, 1)
			So(resp.NextPageToken, ShouldNotEqual, "")
			pageToken := resp.NextPageToken

			// Second request, second page.
			resp, err = rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{Project: projectName},
				PageSize:  1,
				PageToken: pageToken,
			})
			So(err, ShouldBeNil)
			So(len(resp.Runs), ShouldEqual, 1)
			So(resp.NextPageToken, ShouldNotEqual, "")
			pageToken = resp.NextPageToken

			// Third request, no more results.
			resp, err = rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{Project: projectName},
				PageSize:  1,
				PageToken: pageToken,
			})
			So(err, ShouldBeNil)
			So(resp.Runs, ShouldBeEmpty)
			So(resp.NextPageToken, ShouldEqual, "")
		})

		Convey("with matching Run, single CL predicate", func() {
			So(datastore.Put(ctx, r1), ShouldBeNil)
			resp, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{
					Project: projectName,
					GerritChanges: []*apiv0pb.GerritChange{
						&apiv0pb.GerritChange{
							Host:     gHost,
							Change:   1,
							Patchset: 5,
						},
					},
				},
			})
			So(err, ShouldBeNil)
			So(len(resp.Runs), ShouldEqual, 1)
			So(resp.Runs[0], ShouldResembleProto, &apiv0pb.Run{
				Id:         rid1.PublicID(),
				Status:     apiv0pb.Run_SUCCEEDED,
				CreateTime: timestamppb.New(epoch),
				StartTime:  timestamppb.New(epoch.Add(time.Second)),
				UpdateTime: timestamppb.New(epoch.Add(time.Minute)),
				EndTime:    timestamppb.New(epoch.Add(time.Hour)),
				Owner:      "user:foo@example.org",
				Cls: []*apiv0pb.GerritChange{
					{Host: gHost, Change: int64(cl1.ID), Patchset: 5},
				},
			})
		})

		Convey("CL matches but patchset doesn't match", func() {
			So(datastore.Put(ctx, r1), ShouldBeNil)
			So(datastore.Put(ctx, r2), ShouldBeNil)
			resp, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{
					Project: projectName,
					GerritChanges: []*apiv0pb.GerritChange{
						&apiv0pb.GerritChange{
							Host:   gHost,
							Change: 1,
							// A Run exists for patchset 5 but not patchset 4.
							Patchset: 4,
						},
					},
				},
			})
			So(err, ShouldBeNil)
			So(resp.Runs, ShouldBeEmpty)
		})

		Convey("with no matching Run, CL predicate", func() {
			// No Runs put.
			resp, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{
					Project: projectName,
					GerritChanges: []*apiv0pb.GerritChange{
						&apiv0pb.GerritChange{
							Host:     gHost,
							Change:   1,
							Patchset: 5,
						},
					},
				},
			})
			So(err, ShouldBeNil)
			So(resp.Runs, ShouldBeEmpty)
		})

		Convey("query with multiple CLs returns Run that contains all CLs", func() {
			So(datastore.Put(ctx, r1), ShouldBeNil)
			So(datastore.Put(ctx, r2), ShouldBeNil)
			resp, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{
					Project: projectName,
					GerritChanges: []*apiv0pb.GerritChange{
						&apiv0pb.GerritChange{
							Host:     gHost,
							Change:   2,
							Patchset: 7,
						},
						&apiv0pb.GerritChange{
							Host:     gHost,
							Change:   3,
							Patchset: 7,
						},
					},
				},
			})
			So(err, ShouldBeNil)
			So(len(resp.Runs), ShouldEqual, 1)
			So(resp.Runs[0], ShouldResembleProto, &apiv0pb.Run{
				Id:         rid2.PublicID(),
				Status:     apiv0pb.Run_SUCCEEDED,
				CreateTime: timestamppb.New(epoch),
				StartTime:  timestamppb.New(epoch.Add(time.Second)),
				UpdateTime: timestamppb.New(epoch.Add(time.Minute)),
				EndTime:    timestamppb.New(epoch.Add(time.Hour)),
				Owner:      "user:foo@example.org",
				Cls: []*apiv0pb.GerritChange{
					{Host: gHost, Change: int64(cl2.ID), Patchset: 7},
					{Host: gHost, Change: int64(cl3.ID), Patchset: 7},
				},
			})
		})
		Convey("query with multiple CLs returns nothing if no single CL contains all CLs", func() {
			So(datastore.Put(ctx, r1), ShouldBeNil)
			So(datastore.Put(ctx, r2), ShouldBeNil)
			resp, err := rs.SearchRuns(ctx, &apiv0pb.SearchRunsRequest{
				Predicate: &apiv0pb.RunPredicate{
					Project: projectName,
					GerritChanges: []*apiv0pb.GerritChange{
						&apiv0pb.GerritChange{
							Host:     gHost,
							Change:   1,
							Patchset: 5,
						},
						&apiv0pb.GerritChange{
							Host:     gHost,
							Change:   3,
							Patchset: 7,
						},
					},
				},
			})
			So(err, ShouldBeNil)
			So(resp.Runs, ShouldBeEmpty)
		})
	})
}
