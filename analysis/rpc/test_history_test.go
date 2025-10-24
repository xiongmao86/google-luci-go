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

package rpc

import (
	"context"
	"testing"
	"time"

	"cloud.google.com/go/spanner"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/grpc/grpcutil/testing/grpccode"
	rdbpb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/resultdb/rdbperms"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"
	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/analysis/internal/resultdb"
	"go.chromium.org/luci/analysis/internal/testrealms"
	"go.chromium.org/luci/analysis/internal/testresults"
	"go.chromium.org/luci/analysis/internal/testutil"
	"go.chromium.org/luci/analysis/pbutil"
	pb "go.chromium.org/luci/analysis/proto/v1"
)

var (
	gitilesRef = &pb.SourceRef{
		System: &pb.SourceRef_Gitiles{
			Gitiles: &pb.GitilesRef{Host: "my-g-host", Project: "my-g-proj", Ref: "refs/heads/main"},
		},
	}
	gitilesRefHash = pbutil.SourceRefHash(gitilesRef)

	androidRef = &pb.SourceRef{
		System: &pb.SourceRef_AndroidBuild{
			AndroidBuild: &pb.AndroidBuildBranch{DataRealm: "prod", Branch: "git_main"},
		},
	}
	androidRefHash = pbutil.SourceRefHash(androidRef)
)

func TestTestHistoryServer(t *testing.T) {
	ftt.Run("TestHistoryServer", t, func(t *ftt.Test) {
		ctx := testutil.IntegrationTestContext(t)

		ctx = auth.WithState(ctx, &authtest.FakeState{
			Identity: "user:someone@example.com",
			IdentityPermissions: []authtest.RealmPermission{
				{
					Realm:      "project:realm",
					Permission: rdbperms.PermListTestResults,
				},
				{
					Realm:      "project:realm",
					Permission: rdbperms.PermListTestExonerations,
				},
				{
					Realm:      "project:other-realm",
					Permission: rdbperms.PermListTestResults,
				},
				{
					Realm:      "project:other-realm",
					Permission: rdbperms.PermListTestExonerations,
				},
			},
		})

		referenceTime := time.Date(2025, time.February, 12, 0, 0, 0, 0, time.UTC)
		day := 24 * time.Hour

		now := referenceTime.Add(time.Minute * 20)
		ctx, _ = testclock.UseTime(ctx, now)

		var1 := pbutil.Variant("key1", "val1", "key2", "val1")
		var2 := pbutil.Variant("key1", "val2", "key2", "val1")
		var3 := pbutil.Variant("key1", "val2", "key2", "val2")
		var4 := pbutil.Variant("key1", "val1", "key2", "val2")
		var5 := pbutil.Variant("key1", "val3", "key2", "val2")

		// Set up test data in separate transactions to avoid interfering with each other.
		_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
			// Data for Query and QueryStats.
			insertTVR := func(testID, subRealm string, variant *pb.Variant) {
				span.BufferWrite(ctx, (&testresults.TestVariantRealm{
					Project:     "project",
					TestID:      testID,
					SubRealm:    subRealm,
					Variant:     variant,
					VariantHash: pbutil.VariantHash(variant),
				}).SaveUnverified())
			}

			insertTVR("test_id", "realm", var1)
			insertTVR("previous_test_id", "realm", var1)
			insertTVR("test_id", "realm", var2)
			insertTVR("previous_test_id", "realm", var3)
			insertTVR("test_id", "other-realm", var4)
			insertTVR("test_id", "forbidden-realm", var5)

			insertTV := func(partitionTime time.Time, testID string, variant *pb.Variant, invId string, hasUnsubmittedChanges bool, isFromBisection bool, subRealm string) {
				baseTestResult := testresults.NewTestResult().
					WithProject("project").
					WithTestID(testID).
					WithVariantHash(pbutil.VariantHash(variant)).
					WithPartitionTime(partitionTime).
					WithIngestedInvocationID(invId).
					WithSubRealm(subRealm).
					WithStatus(pb.TestResultStatus_PASS).
					WithStatusV2(pb.TestResult_PASSED).
					WithIsFromBisection(isFromBisection).
					WithoutRunDuration()
				if hasUnsubmittedChanges {
					baseTestResult = baseTestResult.WithSources(testresults.Sources{
						Changelists: []testresults.Changelist{
							{
								Host:      "anothergerrit.gerrit.instance",
								Change:    5471,
								Patchset:  6,
								OwnerKind: pb.ChangelistOwnerKind_HUMAN,
							},
							{
								Host:      "mygerrit-review.googlesource.com",
								Change:    4321,
								Patchset:  5,
								OwnerKind: pb.ChangelistOwnerKind_AUTOMATION,
							},
						},
					})
				} else {
					baseTestResult = baseTestResult.WithSources(testresults.Sources{})
				}

				trs := testresults.NewTestVerdict().
					WithBaseTestResult(baseTestResult.Build()).
					WithStatus(pb.TestVerdict_PASSED).
					WithPassedAvgDuration(nil).
					Build()
				for _, tr := range trs {
					span.BufferWrite(ctx, tr.SaveUnverified())
				}
			}

			insertTV(referenceTime.Add(-1*day), "test_id", var1, "inv1", false, false, "realm")
			insertTV(referenceTime.Add(-1*day), "test_id", var1, "inv2", false, false, "realm")
			insertTV(referenceTime.Add(-1*day), "test_id", var2, "inv1", false, false, "realm")
			insertTV(referenceTime.Add(-1*day), "test_id", var2, "inv2", false, true, "realm")

			insertTV(referenceTime.Add(-2*day), "previous_test_id", var1, "inv1", false, false, "realm")
			insertTV(referenceTime.Add(-2*day), "test_id", var1, "inv2", true, false, "realm")
			insertTV(referenceTime.Add(-2*day), "test_id", var2, "inv1", true, false, "realm")

			insertTV(referenceTime.Add(-3*day), "previous_test_id", var3, "inv1", true, false, "realm")

			insertTV(referenceTime.Add(-4*day), "test_id", var4, "inv2", false, false, "other-realm")
			insertTV(referenceTime.Add(-5*day), "test_id", var5, "inv3", false, false, "forbidden-realm")
			return nil
		})
		assert.Loosely(t, err, should.BeNil)

		// Data for QueryRecentPasses.
		err = createPassingResultsTestData(ctx)
		assert.Loosely(t, err, should.BeNil)

		searchClient := &testrealms.FakeClient{}
		server := NewTestHistoryServer(searchClient)

		// Install a fake ResultDB test metadata client in the context.
		fakeRDBClient := &resultdb.FakeClient{
			TestMetadata: []*rdbpb.TestMetadataDetail{
				{
					Project: "project",
					TestId:  "test_id",
					SourceRef: &rdbpb.SourceRef{
						System: &rdbpb.SourceRef_Gitiles{
							Gitiles: &rdbpb.GitilesRef{
								Host: "chromium.googlesource.com",
								Ref:  "refs/heads/other",
							},
						},
					},
				},
				{
					Project: "project",
					TestId:  "test_id",
					SourceRef: &rdbpb.SourceRef{
						System: &rdbpb.SourceRef_Gitiles{
							Gitiles: &rdbpb.GitilesRef{
								Host: "chromium.googlesource.com",
								Ref:  "refs/heads/main",
							},
						},
					},
					TestMetadata: &rdbpb.TestMetadata{
						PreviousTestId: "previous_test_id",
					},
				},
			},
		}
		ctx = resultdb.UseClientForTesting(ctx, fakeRDBClient)

		t.Run("Query", func(t *ftt.Test) {
			req := &pb.QueryTestHistoryRequest{
				Project: "project",
				TestId:  "test_id",
				Predicate: &pb.TestVerdictPredicate{
					SubRealm: "realm",
				},
				FollowTestIdRenaming: true,
				PageSize:             5,
			}

			expectedChangelists := []*pb.Changelist{
				{
					Host:      "anothergerrit.gerrit.instance",
					Change:    5471,
					Patchset:  6,
					OwnerKind: pb.ChangelistOwnerKind_HUMAN,
				},
				{
					Host:      "mygerrit-review.googlesource.com",
					Change:    4321,
					Patchset:  5,
					OwnerKind: pb.ChangelistOwnerKind_AUTOMATION,
				},
			}

			t.Run("unauthorised requests are rejected", func(t *ftt.Test) {
				testPerm := func(ctx context.Context) {
					res, err := server.Query(ctx, req)
					assert.Loosely(t, err, should.ErrLike(`caller does not have permission`))
					assert.Loosely(t, err, should.ErrLike(`in realm "project:realm"`))
					assert.Loosely(t, err, grpccode.ShouldBe(codes.PermissionDenied))
					assert.Loosely(t, res, should.BeNil)
				}

				// No permission.
				ctx = auth.WithState(ctx, &authtest.FakeState{
					Identity: "user:someone@example.com",
				})
				testPerm(ctx)

				// testResults.list only.
				ctx = auth.WithState(ctx, &authtest.FakeState{
					Identity: "user:someone@example.com",
					IdentityPermissions: []authtest.RealmPermission{
						{
							Realm:      "project:realm",
							Permission: rdbperms.PermListTestResults,
						},
						{
							Realm:      "project:other_realm",
							Permission: rdbperms.PermListTestExonerations,
						},
					},
				})
				testPerm(ctx)

				// testExonerations.list only.
				ctx = auth.WithState(ctx, &authtest.FakeState{
					Identity: "user:someone@example.com",
					IdentityPermissions: []authtest.RealmPermission{
						{
							Realm:      "project:other_realm",
							Permission: rdbperms.PermListTestResults,
						},
						{
							Realm:      "project:realm",
							Permission: rdbperms.PermListTestExonerations,
						},
					},
				})
				testPerm(ctx)
			})

			t.Run("invalid requests are rejected", func(t *ftt.Test) {
				req.PageSize = -1
				res, err := server.Query(ctx, req)
				assert.Loosely(t, err, should.NotBeNil)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
				assert.Loosely(t, res, should.BeNil)
			})

			t.Run("test metadata permission denied errors are forwarded to client", func(t *ftt.Test) {
				fakeRDBClient.IsAccessDenied = true
				_, err := server.Query(ctx, req)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.PermissionDenied))
				assert.Loosely(t, err, should.ErrLike("caller does not have permission to query for previous test ID"))
			})

			t.Run("multi-realms", func(t *ftt.Test) {
				req.Predicate.SubRealm = ""
				req.Predicate.VariantPredicate = &pb.VariantPredicate{
					Predicate: &pb.VariantPredicate_Contains{
						Contains: pbutil.Variant("key2", "val2"),
					},
				}
				res, err := server.Query(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryTestHistoryResponse{
					Verdicts: []*pb.TestVerdict{
						{
							TestId:         "previous_test_id",
							VariantHash:    pbutil.VariantHash(var3),
							InvocationId:   "inv1",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-3 * day)),
							Changelists:    expectedChangelists,
						},
						{
							TestId:         "test_id",
							VariantHash:    pbutil.VariantHash(var4),
							InvocationId:   "inv2",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-4 * day)),
						},
					},
				}))
			})

			t.Run("e2e", func(t *ftt.Test) {
				res, err := server.Query(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryTestHistoryResponse{
					Verdicts: []*pb.TestVerdict{
						{
							TestId:         "test_id",
							VariantHash:    pbutil.VariantHash(var1),
							InvocationId:   "inv1",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-1 * day)),
						},
						{
							TestId:         "test_id",
							VariantHash:    pbutil.VariantHash(var1),
							InvocationId:   "inv2",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-1 * day)),
						},
						{
							TestId:         "test_id",
							VariantHash:    pbutil.VariantHash(var2),
							InvocationId:   "inv1",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-1 * day)),
						},
						{
							TestId:         "previous_test_id",
							VariantHash:    pbutil.VariantHash(var1),
							InvocationId:   "inv1",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-2 * day)),
						},
						{
							TestId:         "test_id",
							VariantHash:    pbutil.VariantHash(var1),
							InvocationId:   "inv2",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-2 * day)),
							Changelists:    expectedChangelists,
						},
					},
					NextPageToken: res.NextPageToken,
				}))
				assert.Loosely(t, res.NextPageToken, should.NotBeEmpty)

				req.PageToken = res.NextPageToken
				res, err = server.Query(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryTestHistoryResponse{
					Verdicts: []*pb.TestVerdict{
						{
							TestId:         "test_id",
							VariantHash:    pbutil.VariantHash(var2),
							InvocationId:   "inv1",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-2 * day)),
							Changelists:    expectedChangelists,
						},
						{
							TestId:         "previous_test_id",
							VariantHash:    pbutil.VariantHash(var3),
							InvocationId:   "inv1",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-3 * day)),
							Changelists:    expectedChangelists,
						},
					},
				}))
			})
			t.Run("without follow renames", func(t *ftt.Test) {
				req.FollowTestIdRenaming = false
				req.PageSize = 10
				res, err := server.Query(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				// Two less than the baseline test.
				assert.Loosely(t, len(res.Verdicts), should.Equal(5))
			})

			t.Run("include bisection", func(t *ftt.Test) {
				req.PageSize = 10
				req.Predicate.IncludeBisectionResults = true
				res, err := server.Query(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryTestHistoryResponse{
					Verdicts: []*pb.TestVerdict{
						{
							TestId:         "test_id",
							VariantHash:    pbutil.VariantHash(var1),
							InvocationId:   "inv1",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-1 * day)),
						},
						{
							TestId:         "test_id",
							VariantHash:    pbutil.VariantHash(var1),
							InvocationId:   "inv2",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-1 * day)),
						},
						{
							TestId:         "test_id",
							VariantHash:    pbutil.VariantHash(var2),
							InvocationId:   "inv1",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-1 * day)),
						},
						{
							TestId:         "test_id",
							VariantHash:    pbutil.VariantHash(var2),
							InvocationId:   "inv2",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-1 * day)),
						},
						{
							TestId:         "previous_test_id",
							VariantHash:    pbutil.VariantHash(var1),
							InvocationId:   "inv1",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-2 * day)),
						},
						{
							TestId:         "test_id",
							VariantHash:    pbutil.VariantHash(var1),
							InvocationId:   "inv2",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-2 * day)),
							Changelists:    expectedChangelists,
						},
						{
							TestId:         "test_id",
							VariantHash:    pbutil.VariantHash(var2),
							InvocationId:   "inv1",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-2 * day)),
							Changelists:    expectedChangelists,
						},
						{
							TestId:         "previous_test_id",
							VariantHash:    pbutil.VariantHash(var3),
							InvocationId:   "inv1",
							Status:         pb.TestVerdictStatus_EXPECTED,
							StatusV2:       pb.TestVerdict_PASSED,
							StatusOverride: pb.TestVerdict_NOT_OVERRIDDEN,
							PartitionTime:  timestamppb.New(referenceTime.Add(-3 * day)),
							Changelists:    expectedChangelists,
						},
					},
				}))
			})
		})

		t.Run("QueryStats", func(t *ftt.Test) {
			req := &pb.QueryTestHistoryStatsRequest{
				Project: "project",
				TestId:  "test_id",
				Predicate: &pb.TestVerdictPredicate{
					SubRealm: "realm",
				},
				FollowTestIdRenaming: true,
				PageSize:             3,
			}

			t.Run("unauthorised requests are rejected", func(t *ftt.Test) {
				testPerm := func(ctx context.Context) {
					res, err := server.QueryStats(ctx, req)
					assert.Loosely(t, err, should.ErrLike(`caller does not have permission`))
					assert.Loosely(t, err, should.ErrLike(`in realm "project:realm"`))
					assert.Loosely(t, err, grpccode.ShouldBe(codes.PermissionDenied))
					assert.Loosely(t, res, should.BeNil)
				}

				// No permission.
				ctx = auth.WithState(ctx, &authtest.FakeState{
					Identity: "user:someone@example.com",
				})
				testPerm(ctx)

				// testResults.list only.
				ctx = auth.WithState(ctx, &authtest.FakeState{
					Identity: "user:someone@example.com",
					IdentityPermissions: []authtest.RealmPermission{
						{
							Realm:      "project:realm",
							Permission: rdbperms.PermListTestResults,
						},
						{
							Realm:      "project:other_realm",
							Permission: rdbperms.PermListTestExonerations,
						},
					},
				})
				testPerm(ctx)

				// testExonerations.list only.
				ctx = auth.WithState(ctx, &authtest.FakeState{
					Identity: "user:someone@example.com",
					IdentityPermissions: []authtest.RealmPermission{
						{
							Realm:      "project:other_realm",
							Permission: rdbperms.PermListTestResults,
						},
						{
							Realm:      "project:realm",
							Permission: rdbperms.PermListTestExonerations,
						},
					},
				})
				testPerm(ctx)
			})

			t.Run("invalid requests are rejected", func(t *ftt.Test) {
				req.PageSize = -1
				res, err := server.QueryStats(ctx, req)
				assert.Loosely(t, err, should.NotBeNil)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
				assert.Loosely(t, res, should.BeNil)
			})

			t.Run("test metadata permission denied errors are forwarded to client", func(t *ftt.Test) {
				fakeRDBClient.IsAccessDenied = true
				_, err := server.QueryStats(ctx, req)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.PermissionDenied))
				assert.Loosely(t, err, should.ErrLike("caller does not have permission to query for previous test ID"))
			})

			t.Run("multi-realms", func(t *ftt.Test) {
				req.Predicate.SubRealm = ""
				req.Predicate.VariantPredicate = &pb.VariantPredicate{
					Predicate: &pb.VariantPredicate_Contains{
						Contains: pbutil.Variant("key2", "val2"),
					},
				}
				res, err := server.QueryStats(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryTestHistoryStatsResponse{
					Groups: []*pb.QueryTestHistoryStatsResponse_Group{
						{
							PartitionTime: timestamppb.New(referenceTime.Add(-3 * day)),
							VariantHash:   pbutil.VariantHash(var3),
							ExpectedCount: 1,
							VerdictCounts: &pb.QueryTestHistoryStatsResponse_Group_VerdictCounts{
								Passed: 1,
							},
						},
						{
							PartitionTime: timestamppb.New(referenceTime.Add(-4 * day)),
							VariantHash:   pbutil.VariantHash(var4),
							ExpectedCount: 1,
							VerdictCounts: &pb.QueryTestHistoryStatsResponse_Group_VerdictCounts{
								Passed: 1,
							},
						},
					},
				}))
			})

			t.Run("e2e", func(t *ftt.Test) {
				res, err := server.QueryStats(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryTestHistoryStatsResponse{
					Groups: []*pb.QueryTestHistoryStatsResponse_Group{
						{
							PartitionTime: timestamppb.New(referenceTime.Add(-1 * day)),
							VariantHash:   pbutil.VariantHash(var1),
							ExpectedCount: 2,
							VerdictCounts: &pb.QueryTestHistoryStatsResponse_Group_VerdictCounts{
								Passed: 2,
							},
						},
						{
							PartitionTime: timestamppb.New(referenceTime.Add(-1 * day)),
							VariantHash:   pbutil.VariantHash(var2),
							ExpectedCount: 1,
							VerdictCounts: &pb.QueryTestHistoryStatsResponse_Group_VerdictCounts{
								Passed: 1,
							},
						},
						{
							PartitionTime: timestamppb.New(referenceTime.Add(-2 * day)),
							VariantHash:   pbutil.VariantHash(var1),
							ExpectedCount: 2,
							VerdictCounts: &pb.QueryTestHistoryStatsResponse_Group_VerdictCounts{
								Passed: 2,
							},
						},
					},
					NextPageToken: res.NextPageToken,
				}))
				assert.Loosely(t, res.NextPageToken, should.NotBeEmpty)

				req.PageToken = res.NextPageToken
				res, err = server.QueryStats(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryTestHistoryStatsResponse{
					Groups: []*pb.QueryTestHistoryStatsResponse_Group{
						{
							PartitionTime: timestamppb.New(referenceTime.Add(-2 * day)),
							VariantHash:   pbutil.VariantHash(var2),
							ExpectedCount: 1,
							VerdictCounts: &pb.QueryTestHistoryStatsResponse_Group_VerdictCounts{
								Passed: 1,
							},
						},
						{
							PartitionTime: timestamppb.New(referenceTime.Add(-3 * day)),
							VariantHash:   pbutil.VariantHash(var3),
							ExpectedCount: 1,
							VerdictCounts: &pb.QueryTestHistoryStatsResponse_Group_VerdictCounts{
								Passed: 1,
							},
						},
					},
				}))
			})
			t.Run("without follow renames", func(t *ftt.Test) {
				req.FollowTestIdRenaming = false
				req.PageSize = 10
				res, err := server.QueryStats(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				// One less than the baseline test.
				assert.Loosely(t, len(res.Groups), should.Equal(4))
			})

			t.Run("include bisection", func(t *ftt.Test) {
				req.Predicate.IncludeBisectionResults = true
				req.PageSize = 10
				res, err := server.QueryStats(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryTestHistoryStatsResponse{
					Groups: []*pb.QueryTestHistoryStatsResponse_Group{
						{
							PartitionTime: timestamppb.New(referenceTime.Add(-1 * day)),
							VariantHash:   pbutil.VariantHash(var1),
							ExpectedCount: 2,
							VerdictCounts: &pb.QueryTestHistoryStatsResponse_Group_VerdictCounts{
								Passed: 2,
							},
						},
						{
							PartitionTime: timestamppb.New(referenceTime.Add(-1 * day)),
							VariantHash:   pbutil.VariantHash(var2),
							ExpectedCount: 2,
							VerdictCounts: &pb.QueryTestHistoryStatsResponse_Group_VerdictCounts{
								Passed: 2,
							},
						},
						{
							PartitionTime: timestamppb.New(referenceTime.Add(-2 * day)),
							VariantHash:   pbutil.VariantHash(var1),
							ExpectedCount: 2,
							VerdictCounts: &pb.QueryTestHistoryStatsResponse_Group_VerdictCounts{
								Passed: 2,
							},
						},
						{
							PartitionTime: timestamppb.New(referenceTime.Add(-2 * day)),
							VariantHash:   pbutil.VariantHash(var2),
							ExpectedCount: 1,
							VerdictCounts: &pb.QueryTestHistoryStatsResponse_Group_VerdictCounts{
								Passed: 1,
							},
						},
						{
							PartitionTime: timestamppb.New(referenceTime.Add(-3 * day)),
							VariantHash:   pbutil.VariantHash(var3),
							ExpectedCount: 1,
							VerdictCounts: &pb.QueryTestHistoryStatsResponse_Group_VerdictCounts{
								Passed: 1,
							},
						},
					},
				}))
			})
		})

		t.Run("QueryVariants", func(t *ftt.Test) {
			req := &pb.QueryVariantsRequest{
				Project:              "project",
				TestId:               "test_id",
				SubRealm:             "realm",
				FollowTestIdRenaming: true,
				PageSize:             2,
			}

			t.Run("unauthorised requests are rejected", func(t *ftt.Test) {
				ctx = auth.WithState(ctx, &authtest.FakeState{
					Identity: "user:someone@example.com",
				})
				res, err := server.QueryVariants(ctx, req)
				assert.Loosely(t, err, should.ErrLike(`caller does not have permission`))
				assert.Loosely(t, err, should.ErrLike(`in realm "project:realm"`))
				assert.Loosely(t, err, grpccode.ShouldBe(codes.PermissionDenied))
				assert.Loosely(t, res, should.BeNil)
			})

			t.Run("invalid requests are rejected", func(t *ftt.Test) {
				req.PageSize = -1
				res, err := server.QueryVariants(ctx, req)
				assert.Loosely(t, err, should.NotBeNil)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
				assert.Loosely(t, res, should.BeNil)
			})

			t.Run("test metadata permission denied errors are forwarded to client", func(t *ftt.Test) {
				fakeRDBClient.IsAccessDenied = true
				_, err := server.QueryVariants(ctx, req)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.PermissionDenied))
				assert.Loosely(t, err, should.ErrLike("caller does not have permission to query for previous test ID"))
			})

			t.Run("multi-realms", func(t *ftt.Test) {
				req.PageSize = 0
				req.SubRealm = ""
				req.VariantPredicate = &pb.VariantPredicate{
					Predicate: &pb.VariantPredicate_Contains{
						Contains: pbutil.Variant("key2", "val2"),
					},
				}
				res, err := server.QueryVariants(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryVariantsResponse{
					Variants: []*pb.QueryVariantsResponse_VariantInfo{
						{
							VariantHash: pbutil.VariantHash(var3),
							Variant:     var3,
						},
						{
							VariantHash: pbutil.VariantHash(var4),
							Variant:     var4,
						},
					},
				}))
			})

			t.Run("e2e", func(t *ftt.Test) {
				res, err := server.QueryVariants(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryVariantsResponse{
					Variants: []*pb.QueryVariantsResponse_VariantInfo{
						{
							VariantHash: pbutil.VariantHash(var1),
							Variant:     var1,
						},
						{
							VariantHash: pbutil.VariantHash(var3),
							Variant:     var3,
						},
					},
					NextPageToken: res.NextPageToken,
				}))
				assert.Loosely(t, res.NextPageToken, should.NotBeEmpty)

				req.PageToken = res.NextPageToken
				res, err = server.QueryVariants(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryVariantsResponse{
					Variants: []*pb.QueryVariantsResponse_VariantInfo{
						{
							VariantHash: pbutil.VariantHash(var2),
							Variant:     var2,
						},
					},
				}))
			})
			t.Run("without follow renames", func(t *ftt.Test) {
				req.FollowTestIdRenaming = false
				req.PageSize = 10
				res, err := server.QueryVariants(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				// One less than the baseline test (var3).
				assert.Loosely(t, len(res.Variants), should.Equal(2))
			})
		})

		t.Run("QueryTests", func(t *ftt.Test) {
			searchClient.TestRealms = []testrealms.TestRealm{
				{
					TestID:   "test_id",
					TestName: "test_name",
					Realm:    "project:realm",
				},
				{
					TestID:   "test_id1",
					TestName: "a_special_name",
					Realm:    "project:realm",
				},
				{
					TestID:   "test_id2",
					TestName: "a_special_name2",
					Realm:    "project:realm",
				},
				{
					TestID:   "test_id3",
					TestName: "a_special_name3",
					Realm:    "project:other-realm",
				},
				{
					TestID:   "test_id4",
					TestName: "a_special_name4",
					Realm:    "project:forbidden-realm",
				},
			}

			req := &pb.QueryTestsRequest{
				Project:         "project",
				TestIdSubstring: "test_id",
				SubRealm:        "realm",
				PageSize:        2,
			}

			t.Run("unauthorised requests are rejected", func(t *ftt.Test) {
				ctx = auth.WithState(ctx, &authtest.FakeState{
					Identity: "user:someone@example.com",
				})
				res, err := server.QueryTests(ctx, req)
				assert.Loosely(t, err, should.ErrLike(`caller does not have permission`))
				assert.Loosely(t, err, should.ErrLike(`in realm "project:realm"`))
				assert.Loosely(t, err, grpccode.ShouldBe(codes.PermissionDenied))
				assert.Loosely(t, res, should.BeNil)
			})

			t.Run("invalid requests are rejected", func(t *ftt.Test) {
				req.PageSize = -1
				res, err := server.QueryTests(ctx, req)
				assert.Loosely(t, err, should.NotBeNil)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
				assert.Loosely(t, res, should.BeNil)
			})

			t.Run("multi-realms", func(t *ftt.Test) {
				req.PageSize = 0
				req.SubRealm = ""
				res, err := server.QueryTests(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryTestsResponse{
					TestIds: []string{"test_id", "test_id1", "test_id2", "test_id3"},
				}))
			})

			t.Run("e2e", func(t *ftt.Test) {
				res, err := server.QueryTests(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryTestsResponse{
					TestIds:       []string{"test_id", "test_id1"},
					NextPageToken: res.NextPageToken,
				}))
				assert.Loosely(t, res.NextPageToken, should.NotBeEmpty)

				req.PageToken = res.NextPageToken
				res, err = server.QueryTests(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryTestsResponse{
					TestIds: []string{"test_id2"},
				}))
			})

			t.Run("search on test name", func(t *ftt.Test) {
				req.PageSize = 0
				req.TestIdSubstring = "special_name"
				res, err := server.QueryTests(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res, should.Match(&pb.QueryTestsResponse{
					TestIds: []string{"test_id1", "test_id2"},
				}))
			})
		})
		t.Run("QueryRecentPasses", func(t *ftt.Test) {
			baseReq := &pb.QueryRecentPassesRequest{
				Project:              "project",
				TestId:               "ninja://test/id",
				VariantHash:          "e5aa3a34a834a74f",
				FailurePartitionTime: timestamppb.New(time.Unix(1000, 0)),
				Sources: &pb.Sources{
					BaseSources: &pb.Sources_GitilesCommit{
						GitilesCommit: &pb.GitilesCommit{
							Host:     "my-g-host",
							Project:  "my-g-proj",
							Ref:      "refs/heads/main",
							Position: 105,
						},
					},
				},
				Limit: 5,
			}

			t.Run("invalid requests are rejected", func(t *ftt.Test) {
				req := proto.Clone(baseReq).(*pb.QueryRecentPassesRequest)
				req.Project = ""
				_, err := server.QueryRecentPasses(ctx, req)
				assert.Loosely(t, err, should.ErrLike("project: unspecified"))
				assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))

				req = proto.Clone(baseReq).(*pb.QueryRecentPassesRequest)
				req.TestId = "\xff" // Invalid UTF-8.
				_, err = server.QueryRecentPasses(ctx, req)
				assert.Loosely(t, err, should.ErrLike("test_id: not a valid utf8 string"))
				assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))

				req = proto.Clone(baseReq).(*pb.QueryRecentPassesRequest)
				req.VariantHash = "invalid"
				_, err = server.QueryRecentPasses(ctx, req)
				assert.Loosely(t, err, should.ErrLike("variant_hash: variant hash invalid must match"))
				assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))

				req = proto.Clone(baseReq).(*pb.QueryRecentPassesRequest)
				req.FailurePartitionTime = timestamppb.New(time.Time{})
				_, err = server.QueryRecentPasses(ctx, req)
				assert.Loosely(t, err, should.ErrLike("failure_partition_time: must be a valid, non-zero timestamp"))
				assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))

				req = proto.Clone(baseReq).(*pb.QueryRecentPassesRequest)
				req.Limit = -1
				_, err = server.QueryRecentPasses(ctx, req)
				assert.Loosely(t, err, should.ErrLike("limit: must be non-negative"))
				assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
			})

			t.Run("unauthorised requests are rejected", func(t *ftt.Test) {
				// No permission at all.
				unauthCtx := auth.WithState(ctx, &authtest.FakeState{
					Identity: "user:someone@example.com",
				})
				_, err := server.QueryRecentPasses(unauthCtx, baseReq)
				assert.Loosely(t, err, should.ErrLike(`caller does not have permissions [resultdb.testResults.list] in any realm in project "project"`))
				assert.Loosely(t, err, grpccode.ShouldBe(codes.PermissionDenied))
			})

			t.Run("e2e - source position only (gitiles)", func(t *ftt.Test) {
				req := proto.Clone(baseReq).(*pb.QueryRecentPassesRequest)
				req.Limit = 2 // Set limit to prevent fallback.
				res, err := server.QueryRecentPasses(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				// inv-3 has position 102, inv-2 has position 101. Both are <= 105.
				// inv-4 (pos 106) is excluded.
				// inv-1 (time 1) is excluded because failureTime(1000) - 14d is > 1.
				assert.Loosely(t, res.PassingResults, should.HaveLength(2))
				assert.That(t, res.PassingResults[0].RootInvocationId, should.Equal("inv-3"))
				assert.That(t, res.PassingResults[1].RootInvocationId, should.Equal("inv-2"))
			})

			t.Run("e2e - source position only (android)", func(t *ftt.Test) {
				req := proto.Clone(baseReq).(*pb.QueryRecentPassesRequest)
				req.Limit = 2 // Set limit to prevent fallback.
				req.Sources = &pb.Sources{
					BaseSources: &pb.Sources_SubmittedAndroidBuild{
						SubmittedAndroidBuild: &pb.SubmittedAndroidBuild{
							DataRealm: "prod",
							Branch:    "git_main",
							BuildId:   2002,
						},
					},
				}
				res, err := server.QueryRecentPasses(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res.PassingResults, should.HaveLength(2))
				assert.That(t, res.PassingResults[0].RootInvocationId, should.Equal("inv-android-2"))
				assert.That(t, res.PassingResults[1].RootInvocationId, should.Equal("inv-android-1"))
			})

			t.Run("e2e - chronological only", func(t *ftt.Test) {
				req := proto.Clone(baseReq).(*pb.QueryRecentPassesRequest)
				req.Sources = nil // No sources, forces chronological search.
				req.FailurePartitionTime = timestamppb.New(time.Unix(500, 0))

				res, err := server.QueryRecentPasses(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				// inv-4 (time 400), inv-3 (time 300), inv-2 (time 200), inv-1 (time 100/101).
				assert.Loosely(t, res.PassingResults, should.HaveLength(4))
				assert.That(t, res.PassingResults[0].RootInvocationId, should.Equal("inv-4"))
				assert.That(t, res.PassingResults[1].RootInvocationId, should.Equal("inv-3"))
				assert.That(t, res.PassingResults[2].RootInvocationId, should.Equal("inv-2"))
				assert.That(t, res.PassingResults[3].RootInvocationId, should.Equal("inv-1"))
			})

			t.Run("e2e - fallback to chronological", func(t *ftt.Test) {
				req := proto.Clone(baseReq).(*pb.QueryRecentPassesRequest)
				// This ensures the 14-day lookback for the source-position query only finds 2 results.
				req.FailurePartitionTime = timestamppb.New(time.Unix(90, 0).Add(sourcePositionLookback))
				req.Limit = 3 // Find more than the 2 results available via source position.
				res, err := server.QueryRecentPasses(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res.PassingResults, should.HaveLength(3))
				// First 2 from source position, in source position order.
				assert.That(t, res.PassingResults[0].RootInvocationId, should.Equal("inv-3"))
				assert.That(t, res.PassingResults[1].RootInvocationId, should.Equal("inv-2"))
				// Third one is the next most recent chronologically (inv-4),
				// as inv-3 and inv-2 are already seen.
				assert.That(t, res.PassingResults[2].RootInvocationId, should.Equal("inv-4"))
			})

			t.Run("e2e - limit is respected", func(t *ftt.Test) {
				req := proto.Clone(baseReq).(*pb.QueryRecentPassesRequest)
				req.Sources = nil // Chronological only.
				req.Limit = 2
				res, err := server.QueryRecentPasses(ctx, req)
				assert.Loosely(t, err, should.BeNil)
				assert.Loosely(t, res.PassingResults, should.HaveLength(2))
				assert.That(t, res.PassingResults[0].RootInvocationId, should.Equal("inv-4"))
				assert.That(t, res.PassingResults[1].RootInvocationId, should.Equal("inv-3"))
			})
		})
	})
}

func TestValidateQueryTestHistoryRequest(t *testing.T) {
	t.Parallel()

	ftt.Run("validateQueryTestHistoryRequest", t, func(t *ftt.Test) {
		req := &pb.QueryTestHistoryRequest{
			Project: "project",
			TestId:  "test_id",
			Predicate: &pb.TestVerdictPredicate{
				SubRealm: "realm",
			},
			PageSize: 5,
		}

		t.Run("valid", func(t *ftt.Test) {
			err := validateQueryTestHistoryRequest(req)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("no project", func(t *ftt.Test) {
			req.Project = ""
			err := validateQueryTestHistoryRequest(req)
			assert.Loosely(t, err, should.ErrLike("project: unspecified"))
		})

		t.Run("invalid project", func(t *ftt.Test) {
			req.Project = "project:realm"
			err := validateQueryTestHistoryRequest(req)
			assert.Loosely(t, err, should.ErrLike(`project: must match ^[a-z0-9\-]{1,40}$`))
		})

		t.Run("no test_id", func(t *ftt.Test) {
			req.TestId = ""
			err := validateQueryTestHistoryRequest(req)
			assert.Loosely(t, err, should.ErrLike("test_id: unspecified"))
		})

		t.Run("invalid test_id", func(t *ftt.Test) {
			req.TestId = "\xFF"
			err := validateQueryTestHistoryRequest(req)
			assert.Loosely(t, err, should.ErrLike("test_id: not a valid utf8 string"))
		})

		t.Run("no predicate", func(t *ftt.Test) {
			req.Predicate = nil
			err := validateQueryTestHistoryRequest(req)
			assert.Loosely(t, err, should.ErrLike("predicate"))
			assert.Loosely(t, err, should.ErrLike("unspecified"))
		})

		t.Run("no page size", func(t *ftt.Test) {
			req.PageSize = 0
			err := validateQueryTestHistoryRequest(req)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("negative page size", func(t *ftt.Test) {
			req.PageSize = -1
			err := validateQueryTestHistoryRequest(req)
			assert.Loosely(t, err, should.ErrLike("page_size"))
			assert.Loosely(t, err, should.ErrLike("negative"))
		})
	})
}

func TestValidateQueryTestHistoryStatsRequest(t *testing.T) {
	t.Parallel()

	ftt.Run("validateQueryTestHistoryStatsRequest", t, func(t *ftt.Test) {
		req := &pb.QueryTestHistoryStatsRequest{
			Project: "project",
			TestId:  "test_id",
			Predicate: &pb.TestVerdictPredicate{
				SubRealm: "realm",
			},
			PageSize: 5,
		}

		t.Run("valid", func(t *ftt.Test) {
			err := validateQueryTestHistoryStatsRequest(req)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("no project", func(t *ftt.Test) {
			req.Project = ""
			err := validateQueryTestHistoryStatsRequest(req)
			assert.Loosely(t, err, should.ErrLike("project: unspecified"))
		})

		t.Run("invalid project", func(t *ftt.Test) {
			req.Project = "project:realm"
			err := validateQueryTestHistoryStatsRequest(req)
			assert.Loosely(t, err, should.ErrLike(`project: must match ^[a-z0-9\-]{1,40}$`))
		})

		t.Run("no test_id", func(t *ftt.Test) {
			req.TestId = ""
			err := validateQueryTestHistoryStatsRequest(req)
			assert.Loosely(t, err, should.ErrLike("test_id: unspecified"))
		})

		t.Run("invalid test_id", func(t *ftt.Test) {
			req.TestId = "\xFF"
			err := validateQueryTestHistoryStatsRequest(req)
			assert.Loosely(t, err, should.ErrLike("test_id: not a valid utf8 string"))
		})

		t.Run("no predicate", func(t *ftt.Test) {
			req.Predicate = nil
			err := validateQueryTestHistoryStatsRequest(req)
			assert.Loosely(t, err, should.ErrLike("predicate"))
			assert.Loosely(t, err, should.ErrLike("unspecified"))
		})

		t.Run("no page size", func(t *ftt.Test) {
			req.PageSize = 0
			err := validateQueryTestHistoryStatsRequest(req)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("negative page size", func(t *ftt.Test) {
			req.PageSize = -1
			err := validateQueryTestHistoryStatsRequest(req)
			assert.Loosely(t, err, should.ErrLike("page_size"))
			assert.Loosely(t, err, should.ErrLike("negative"))
		})
	})
}

func TestValidateQueryVariantsRequest(t *testing.T) {
	t.Parallel()

	ftt.Run("validateQueryVariantsRequest", t, func(t *ftt.Test) {
		req := &pb.QueryVariantsRequest{
			Project:  "project",
			TestId:   "test_id",
			PageSize: 5,
		}

		t.Run("valid", func(t *ftt.Test) {
			err := validateQueryVariantsRequest(req)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("no project", func(t *ftt.Test) {
			req.Project = ""
			err := validateQueryVariantsRequest(req)
			assert.Loosely(t, err, should.ErrLike("project: unspecified"))
		})

		t.Run("invalid project", func(t *ftt.Test) {
			req.Project = "project:realm"
			err := validateQueryVariantsRequest(req)
			assert.Loosely(t, err, should.ErrLike(`project: must match ^[a-z0-9\-]{1,40}$`))
		})

		t.Run("no test_id", func(t *ftt.Test) {
			req.TestId = ""
			err := validateQueryVariantsRequest(req)
			assert.Loosely(t, err, should.ErrLike("test_id: unspecified"))
		})

		t.Run("invalid test_id", func(t *ftt.Test) {
			req.TestId = "\xFF"
			err := validateQueryVariantsRequest(req)
			assert.Loosely(t, err, should.ErrLike("test_id: not a valid utf8 string"))
		})

		t.Run("bad sub_realm", func(t *ftt.Test) {
			req.SubRealm = "a:realm"
			err := validateQueryVariantsRequest(req)
			assert.Loosely(t, err, should.ErrLike("sub_realm: bad project-scoped realm name"))
		})

		t.Run("no page size", func(t *ftt.Test) {
			req.PageSize = 0
			err := validateQueryVariantsRequest(req)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("negative page size", func(t *ftt.Test) {
			req.PageSize = -1
			err := validateQueryVariantsRequest(req)
			assert.Loosely(t, err, should.ErrLike("page_size"))
			assert.Loosely(t, err, should.ErrLike("negative"))
		})
	})
}

func TestValidateQueryTestsRequest(t *testing.T) {
	t.Parallel()

	ftt.Run("validateQueryTestsRequest", t, func(t *ftt.Test) {
		req := &pb.QueryTestsRequest{
			Project:         "project",
			TestIdSubstring: "test_id",
			PageSize:        5,
		}

		t.Run("valid", func(t *ftt.Test) {
			err := validateQueryTestsRequest(req)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("no project", func(t *ftt.Test) {
			req.Project = ""
			err := validateQueryTestsRequest(req)
			assert.Loosely(t, err, should.ErrLike("project: unspecified"))
		})

		t.Run("invalid project", func(t *ftt.Test) {
			req.Project = "project:realm"
			err := validateQueryTestsRequest(req)
			assert.Loosely(t, err, should.ErrLike(`project: must match ^[a-z0-9\-]{1,40}$`))
		})

		t.Run("no test_id_substring", func(t *ftt.Test) {
			req.TestIdSubstring = ""
			err := validateQueryTestsRequest(req)
			assert.Loosely(t, err, should.ErrLike("test_id_substring: unspecified"))
		})

		t.Run("bad test_id_substring", func(t *ftt.Test) {
			req.TestIdSubstring = "\xFF"
			err := validateQueryTestsRequest(req)
			assert.Loosely(t, err, should.ErrLike("test_id_substring: not a valid utf8 string"))
		})

		t.Run("bad sub_realm", func(t *ftt.Test) {
			req.SubRealm = "a:realm"
			err := validateQueryTestsRequest(req)
			assert.Loosely(t, err, should.ErrLike("sub_realm: bad project-scoped realm name"))
		})

		t.Run("no page size", func(t *ftt.Test) {
			req.PageSize = 0
			err := validateQueryTestsRequest(req)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("negative page size", func(t *ftt.Test) {
			req.PageSize = -1
			err := validateQueryTestsRequest(req)
			assert.Loosely(t, err, should.ErrLike("page_size"))
			assert.Loosely(t, err, should.ErrLike("negative"))
		})
	})
}

func createPassingResultsTestData(ctx context.Context) error {
	// Common values.
	project := "project"
	testID := "ninja://test/id"
	variantHash := "e5aa3a34a834a74f"

	// Create rows for TestResultsBySourcePosition.
	var sourcePosMutations []*spanner.Mutation
	// Gitiles passes
	sourcePosMutations = append(sourcePosMutations, sourcePosTestResult(project, "realm", testID, variantHash, gitilesRefHash, 101, "inv-2", time.Unix(200, 0), true))
	sourcePosMutations = append(sourcePosMutations, sourcePosTestResult(project, "other-realm", testID, variantHash, gitilesRefHash, 102, "inv-3", time.Unix(300, 0), true))
	sourcePosMutations = append(sourcePosMutations, sourcePosTestResult(project, "realm", testID, variantHash, gitilesRefHash, 106, "inv-4", time.Unix(400, 0), true))
	// A fail to ensure we filter by status.
	sourcePosMutations = append(sourcePosMutations, sourcePosTestResult(project, "realm", testID, variantHash, gitilesRefHash, 103, "inv-fail", time.Unix(350, 0), false))
	// A pass in an unauthorized realm.
	sourcePosMutations = append(sourcePosMutations, sourcePosTestResult(project, "forbidden-realm", testID, variantHash, gitilesRefHash, 104, "inv-unauth", time.Unix(360, 0), true))
	// An old pass that should be filtered by time.
	sourcePosMutations = append(sourcePosMutations, sourcePosTestResult(project, "realm", testID, variantHash, gitilesRefHash, 100, "inv-1", time.Unix(1, 0), true))

	// Android passes
	sourcePosMutations = append(sourcePosMutations, sourcePosTestResult(project, "realm", testID, variantHash, androidRefHash, 2001, "inv-android-1", time.Unix(500, 0), true))
	sourcePosMutations = append(sourcePosMutations, sourcePosTestResult(project, "realm", testID, variantHash, androidRefHash, 2002, "inv-android-2", time.Unix(600, 0), true))

	// Create rows for TestResults (chronological).
	var chronoMutations []*spanner.Mutation
	// Multiple results in the same root invocation should be grouped.
	chronoMutations = append(chronoMutations, chronoTestResult(project, "realm", testID, variantHash, "inv-1", 1, time.Unix(100, 0), true))
	chronoMutations = append(chronoMutations, chronoTestResult(project, "realm", testID, variantHash, "inv-1", 2, time.Unix(101, 0), true))
	chronoMutations = append(chronoMutations, chronoTestResult(project, "realm", testID, variantHash, "inv-2", 1, time.Unix(200, 0), true))
	chronoMutations = append(chronoMutations, chronoTestResult(project, "other-realm", testID, variantHash, "inv-3", 1, time.Unix(300, 0), true))
	chronoMutations = append(chronoMutations, chronoTestResult(project, "realm", testID, variantHash, "inv-4", 1, time.Unix(400, 0), true))
	// A fail to ensure we filter by status.
	chronoMutations = append(chronoMutations, chronoTestResult(project, "realm", testID, variantHash, "inv-fail", 1, time.Unix(350, 0), false))
	// A pass in an unauthorized realm.
	chronoMutations = append(chronoMutations, chronoTestResult(project, "forbidden-realm", testID, variantHash, "inv-unauth", 1, time.Unix(360, 0), true))

	// Use a separate transaction for this test data to avoid interacting with other tests.
	_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
		span.BufferWrite(ctx, append(sourcePosMutations, chronoMutations...)...)
		return nil
	})
	return err
}

func sourcePosTestResult(project, realm, testID, variantHash string, sourceRefHash []byte, pos int64, invID string, partitionTime time.Time, passed bool) *spanner.Mutation {
	status := rdbpb.TestStatus_FAIL
	if passed {
		status = rdbpb.TestStatus_PASS
	}
	return spanner.Insert("TestResultsBySourcePosition",
		[]string{"Project", "SubRealm", "TestId", "VariantHash", "SourceRefHash", "SourcePosition", "RootInvocationId", "InvocationId", "ResultId", "PartitionTime", "Status", "IsUnexpected", "ChangelistHosts", "ChangelistChanges", "ChangelistPatchsets", "ChangelistOwnerKinds", "HasDirtySources"},
		[]interface{}{project, realm, testID, variantHash, sourceRefHash, pos, invID, invID, "result-0", partitionTime, int64(status), false, []string{}, []int64{}, []int64{}, []string{}, false})
}

func chronoTestResult(project, realm, testID, variantHash, invID string, runIndex int, partitionTime time.Time, passed bool) *spanner.Mutation {
	statusV2 := pb.TestResult_FAILED
	statusV1 := rdbpb.TestStatus_FAIL
	if passed {
		statusV2 = pb.TestResult_PASSED
		statusV1 = rdbpb.TestStatus_PASS
	}
	return spanner.Insert("TestResults",
		[]string{"Project", "SubRealm", "TestId", "VariantHash", "IngestedInvocationId", "RunIndex", "ResultIndex", "PartitionTime", "Status", "StatusV2", "ChangelistHosts", "ChangelistChanges", "ChangelistPatchsets", "ChangelistOwnerKinds"},
		[]interface{}{project, realm, testID, variantHash, invID, int64(runIndex), int64(0), partitionTime, int64(statusV1), int64(statusV2), []string{}, []int64{}, []int64{}, []string{}})
}
