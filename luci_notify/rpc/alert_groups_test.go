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

package rpc

import (
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/grpc/grpcutil/testing/grpccode"
	alertgroups "go.chromium.org/luci/luci_notify/internal/alert_groups"
	"go.chromium.org/luci/luci_notify/internal/sorbet"
	"go.chromium.org/luci/server/auth/authtest"
	"go.chromium.org/luci/server/caching"
	"go.chromium.org/luci/server/span"

	pb "go.chromium.org/luci/luci_notify/api/service/v1"
	"go.chromium.org/luci/luci_notify/internal/testutil"
)

func TestAlertGroups(t *testing.T) {
	ftt.Run("With an AlertGroups server", t, func(t *ftt.Test) {
		ctx := testutil.IntegrationTestContext(t)
		ctx = caching.WithEmptyProcessCache(ctx)

		// For user identification.
		ctx = authtest.MockAuthConfig(ctx)
		ctx = fakeAuth().withReadAccess().setInContext(ctx)

		sc := sorbet.NewFakeClient()
		server := NewAlertGroupsServer(sc)

		t.Run("GetAlertGroup", func(t *ftt.Test) {
			t.Run("Not found", func(t *ftt.Test) {
				_, err := server.GetAlertGroup(ctx, &pb.GetAlertGroupRequest{
					Name: "alertGroups/non-existent",
				})
				assert.Loosely(t, err, grpccode.ShouldBe(codes.NotFound))
			})

			t.Run("Found", func(t *ftt.Test) {
				existing := alertgroups.NewAlertGroupBuilder().CreateInDB(ctx, t)
				got, err := server.GetAlertGroup(ctx, &pb.GetAlertGroupRequest{
					Name: existing.Name,
				})
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, got, should.Resemble(toAlertGroupProto(existing)))
			})
		})

		t.Run("ListAlertGroups", func(t *ftt.Test) {

			existing := []*alertgroups.AlertGroup{
				alertgroups.NewAlertGroupBuilder().WithName("alertGroups/1").CreateInDB(ctx, t),
				alertgroups.NewAlertGroupBuilder().WithName("alertGroups/2").CreateInDB(ctx, t),
			}

			got, err := server.ListAlertGroups(ctx, &pb.ListAlertGroupsRequest{})
			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, got.AlertGroups, should.HaveLength(2))
			for i := range existing {
				assert.Loosely(t, got.AlertGroups[i], should.Resemble(toAlertGroupProto(existing[i])))
			}
			assert.Loosely(t, got.NextPageToken, should.BeEmpty)

		})

		t.Run("CreateAlertGroup", func(t *ftt.Test) {

			t.Run("Unauthorized", func(t *ftt.Test) {

				ctx = fakeAuth().setInContext(ctx) // No Write access
				req := &pb.CreateAlertGroupRequest{
					AlertGroup: &pb.AlertGroup{
						Name:        "alertGroups/new",
						DisplayName: "New Alert Group",
						AlertNames:  []string{"alerts/1"},
					},
				}
				_, err := server.CreateAlertGroup(ctx, req)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.PermissionDenied))
			})

			t.Run("Success", func(t *ftt.Test) {
				ctx = fakeAuth().withWriteAccess().setInContext(ctx)

				req := &pb.CreateAlertGroupRequest{
					AlertGroup: &pb.AlertGroup{
						Name:        "alertGroups/new",
						DisplayName: "New Alert Group",
						AlertNames:  []string{"alerts/1"},
					},
				}
				got, err := server.CreateAlertGroup(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, got.Name, should.Equal("alertGroups/new"))
				assert.Loosely(t, got.DisplayName, should.Equal("New Alert Group"))
				assert.Loosely(t, got.AlertNames, should.Resemble([]string{"alerts/1"}))
				assert.Loosely(t, time.Since(got.CreateTime.AsTime()), should.BeLessThan(2*time.Second))
				assert.Loosely(t, got.UpdateTime, should.Equal(got.CreateTime))
				assert.Loosely(t, got.Etag, should.Equal((&alertgroups.AlertGroup{DisplayName: "New Alert Group", AlertNames: []string{"alerts/1"}}).Etag()))
			})

		})

		t.Run("UpdateAlertGroup", func(t *ftt.Test) {
			t.Run("Unauthorized", func(t *ftt.Test) {

				ctx = fakeAuth().setInContext(ctx) // No Write access
				req := &pb.UpdateAlertGroupRequest{
					AlertGroup: &pb.AlertGroup{
						Name: "alertGroups/existing",
					},
				}
				_, err := server.UpdateAlertGroup(ctx, req)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.PermissionDenied))
			})

			t.Run("Success with mask", func(t *ftt.Test) {
				ctx = fakeAuth().withWriteAccess().setInContext(ctx)
				existing := alertgroups.NewAlertGroupBuilder().CreateInDB(ctx, t)

				req := &pb.UpdateAlertGroupRequest{
					AlertGroup: &pb.AlertGroup{
						Name:        existing.Name,
						DisplayName: "Updated Display Name",
						AlertNames:  []string{"alerts/updated"},
						Etag:        existing.Etag(),
					},
					UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
				}

				got, err := server.UpdateAlertGroup(ctx, req)

				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, got.DisplayName, should.Equal("Updated Display Name"))
				assert.Loosely(t, got.AlertNames, should.Resemble(existing.AlertNames)) // Not updated.
				assert.Loosely(t, got.Etag, should.Equal((&alertgroups.AlertGroup{DisplayName: "Updated Display Name", AlertNames: existing.AlertNames}).Etag()))

			})

			t.Run("Wrong Etag", func(t *ftt.Test) {
				ctx = fakeAuth().withWriteAccess().setInContext(ctx)
				existing := alertgroups.NewAlertGroupBuilder().CreateInDB(ctx, t)

				req := &pb.UpdateAlertGroupRequest{
					AlertGroup: &pb.AlertGroup{
						Name:        existing.Name,
						DisplayName: "Updated Display Name",
						AlertNames:  []string{"alerts/updated"},
						Etag:        "wrong etag",
					},
				}

				_, err := server.UpdateAlertGroup(ctx, req)

				assert.Loosely(t, err, grpccode.ShouldBe(codes.Aborted))
				assert.Loosely(t, err, should.ErrLike("etag mismatch"))
			})

		})

		t.Run("DeleteAlertGroup", func(t *ftt.Test) {
			t.Run("Unauthorized", func(t *ftt.Test) {

				ctx = fakeAuth().setInContext(ctx) // No Write access
				req := &pb.DeleteAlertGroupRequest{
					Name: "alertGroups/existing",
				}
				_, err := server.DeleteAlertGroup(ctx, req)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.PermissionDenied))
			})

			t.Run("Success", func(t *ftt.Test) {
				ctx = fakeAuth().withWriteAccess().setInContext(ctx)
				existing := alertgroups.NewAlertGroupBuilder().CreateInDB(ctx, t)
				_, err := server.DeleteAlertGroup(ctx, &pb.DeleteAlertGroupRequest{
					Name: existing.Name,
				})
				assert.Loosely(t, err, should.BeNil)

				_, err = alertgroups.Read(span.Single(ctx), existing.Name)
				assert.Loosely(t, err, should.Equal(alertgroups.ErrNotExists))

			})
		})

		t.Run("AnalyzeAlertGroup", func(t *ftt.Test) {
			t.Run("Success", func(t *ftt.Test) {
				existing := alertgroups.NewAlertGroupBuilder().
					WithAlertNames([]string{"alerts/first", "alerts/second"}).
					CreateInDB(ctx, t)

				req := &pb.AnalyzeAlertGroupRequest{
					Name: existing.Name,
				}

				resp, err := server.AnalyzeAlertGroup(ctx, req)

				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, resp.Confidence, should.Equal(0.8))
			})
		})
		t.Run("SuggestAlertGroupTitle", func(t *ftt.Test) {

			t.Run("Success", func(t *ftt.Test) {
				req := &pb.SuggestAlertGroupTitleRequest{}

				resp, err := server.SuggestAlertGroupTitle(ctx, req)

				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, resp.Confidence, should.Equal(0.8))
			})
		})
	})
}
