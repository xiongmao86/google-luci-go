// Copyright 2019 The LUCI Authors.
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

package recorder

import (
	"fmt"
	"strings"
	"testing"

	"cloud.google.com/go/spanner"
	"github.com/golang/protobuf/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"

	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/grpc/grpcutil/testing/grpccode"
	"go.chromium.org/luci/server/caching"
	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/resultdb/internal/config"
	"go.chromium.org/luci/resultdb/internal/exonerations"
	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/rootinvocations"
	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/internal/testutil/insert"
	"go.chromium.org/luci/resultdb/internal/workunits"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

func TestBatchCreateTestExonerations(t *testing.T) {
	ftt.Run(`BatchCreateTestExonerations`, t, func(t *ftt.Test) {
		ctx := testutil.SpannerTestContext(t)
		ctx = caching.WithEmptyProcessCache(ctx) // For config in-process cache.
		ctx = memory.Use(ctx)                    // For config datastore cache.
		err := config.SetServiceConfigForTesting(ctx, config.CreatePlaceHolderServiceConfig())
		assert.NoErr(t, err)

		recorder := newTestRecorderServer()

		rootInvID := rootinvocations.ID("root-inv-id")
		wuID1 := workunits.ID{
			RootInvocationID: "root-inv-id",
			WorkUnitID:       "work-unit:child-1",
		}
		wuID2 := workunits.ID{
			RootInvocationID: "root-inv-id",
			WorkUnitID:       "work-unit:child-2",
		}

		// Create some sample work units and a sample invocation.
		var ms []*spanner.Mutation
		ms = append(ms, insert.RootInvocationWithRootWorkUnit(rootinvocations.NewBuilder(rootInvID).Build())...)
		ms = append(ms, insert.WorkUnit(workunits.NewBuilder(rootInvID, "work-unit:child-1").WithState(pb.WorkUnit_ACTIVE).Build())...)
		ms = append(ms, insert.WorkUnit(workunits.NewBuilder(rootInvID, "work-unit:child-2").WithState(pb.WorkUnit_ACTIVE).Build())...)
		testutil.MustApply(ctx, t, ms...)

		testID1 := &pb.TestIdentifier{
			ModuleName:    "//infra/junit_tests",
			ModuleScheme:  "junit",
			ModuleVariant: pbutil.Variant("key", "value"),
			CoarseName:    "org.chromium.go.luci",
			FineName:      "ATests",
			CaseName:      "A",
		}
		testID2 := &pb.TestIdentifier{
			ModuleName:    "//infra/special_junit_tests",
			ModuleScheme:  "junit",
			ModuleVariant: pbutil.Variant("key", "value"),
			CoarseName:    "org.chromium.go.luci",
			FineName:      "BTests",
			CaseName:      "B",
		}

		req := &pb.BatchCreateTestExonerationsRequest{
			Requests: []*pb.CreateTestExonerationRequest{
				{
					Parent: wuID1.Name(),
					TestExoneration: &pb.TestExoneration{
						TestIdStructured: testID1,
						ExplanationHtml:  "Unexpected pass.",
						Reason:           pb.ExonerationReason_UNEXPECTED_PASS,
					},
				},
				{
					Parent: wuID2.Name(),
					TestExoneration: &pb.TestExoneration{
						TestIdStructured: testID2,
						ExplanationHtml:  "Unexpected pass.",
						Reason:           pb.ExonerationReason_UNEXPECTED_PASS,
					},
				},
			},
			RequestId: "request-id",
		}

		token, err := generateWorkUnitUpdateToken(ctx, wuID1)
		assert.Loosely(t, err, should.BeNil)
		ctx = metadata.NewIncomingContext(ctx, metadata.Pairs(pb.UpdateTokenMetadataKey, token))

		t.Run("request validation", func(t *ftt.Test) {
			t.Run("parent", func(t *ftt.Test) {
				t.Run("invalid", func(t *ftt.Test) {
					req.Parent = "invalid value"
					_, err := recorder.BatchCreateTestExonerations(ctx, req)
					assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
					assert.Loosely(t, err, should.ErrLike("parent: does not match pattern"))
				})
				t.Run("both parent and invocation set", func(t *ftt.Test) {
					req.Parent = wuID1.Name()
					req.Invocation = "invocations/inv-id"
					_, err := recorder.BatchCreateTestExonerations(ctx, req)
					assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
					assert.Loosely(t, err, should.ErrLike("invocation: must not be specified if parent is specified"))
				})
			})
			t.Run("invocation", func(t *ftt.Test) {
				t.Run("invalid", func(t *ftt.Test) {
					req.Parent = ""
					req.Invocation = "this is an invalid invocation name"
					_, err := recorder.BatchCreateTestExonerations(ctx, req)
					assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
					assert.Loosely(t, err, should.ErrLike("invocation: does not match"))
				})
			})
			t.Run(`too many requests`, func(t *ftt.Test) {
				req.Requests = make([]*pb.CreateTestExonerationRequest, 1000)
				_, err := recorder.BatchCreateTestExonerations(ctx, req)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
				assert.Loosely(t, err, should.ErrLike(`requests: the number of requests in the batch (1000) exceeds 500`))
			})
			t.Run(`requests too large`, func(t *ftt.Test) {
				req.Requests[0].Parent = strings.Repeat("a", pbutil.MaxBatchRequestSize)
				_, err := recorder.BatchCreateTestExonerations(ctx, req)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
				assert.Loosely(t, err, should.ErrLike(`requests: the size of all requests is too large`))
			})
			t.Run("sub-request", func(t *ftt.Test) {
				t.Run("parent", func(t *ftt.Test) {
					t.Run("unspecified", func(t *ftt.Test) {
						req.Requests[1].Parent = ""
						_, err := recorder.BatchCreateTestExonerations(ctx, req)
						assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
						assert.Loosely(t, err, should.ErrLike("requests[1]: parent: unspecified"))
					})
					t.Run("invalid", func(t *ftt.Test) {
						req.Requests[1].Parent = "invalid value"
						_, err := recorder.BatchCreateTestExonerations(ctx, req)
						assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
						assert.Loosely(t, err, should.ErrLike("requests[1]: parent: does not match pattern "))
					})
					t.Run("parents in different root invocations", func(t *ftt.Test) {
						req.Requests[0].Parent = "rootInvocations/root-inv-1/workUnits/work-unit"
						req.Requests[1].Parent = "rootInvocations/root-inv-2/workUnits/work-unit"
						_, err := recorder.BatchCreateTestExonerations(ctx, req)
						assert.That(t, err, grpccode.ShouldBe(codes.InvalidArgument))
						assert.That(t, err, should.ErrLike(`requests[1]: parent: all test results in a batch must belong to the same root invocation; got "rootInvocations/root-inv-2", want "rootInvocations/root-inv-1"`))
					})
					t.Run("unmatched parent in requests", func(t *ftt.Test) {
						req.Parent = wuID1.Name()
						_, err := recorder.BatchCreateTestExonerations(ctx, req)
						assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
						assert.Loosely(t, err, should.ErrLike(`requests[1]: parent: must be either empty or equal to "rootInvocations/root-inv-id/workUnits/work-unit:child-1", but got "rootInvocations/root-inv-id/workUnits/work-unit:child-2"`))
					})
					t.Run("set in conjuntion with invocation at the top-level", func(t *ftt.Test) {
						req.Invocation = "invocations/foo"
						_, err := recorder.BatchCreateTestExonerations(ctx, req)
						assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
						assert.Loosely(t, err, should.ErrLike("requests[0]: parent: must not be set if `invocation` is set on top-level batch request"))
					})
					t.Run("mixed invocations and parents set at the child request-level", func(t *ftt.Test) {
						req.Requests[1].Invocation = "invocations/foo"
						req.Requests[1].Parent = ""
						_, err := recorder.BatchCreateTestExonerations(ctx, req)
						assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
						assert.Loosely(t, err, should.ErrLike(`requests[1]: invocation: may not be set at the request-level unless also set at the batch-level`))
					})
				})
				t.Run("invocation", func(t *ftt.Test) {
					req.Parent = ""
					for _, r := range req.Requests {
						r.Parent = ""
					}

					t.Run("set in conjunction with parent at the top-level", func(t *ftt.Test) {
						req.Parent = wuID1.Name()
						req.Requests[1].Invocation = "invocations/bar"
						_, err := recorder.BatchCreateTestExonerations(ctx, req)
						assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
						assert.Loosely(t, err, should.ErrLike("requests[1]: invocation: must not be set if `parent` is set on top-level batch request"))
					})
					t.Run("unmatched invocation in requests", func(t *ftt.Test) {
						req.Invocation = "invocations/foo"
						req.Requests[1].Invocation = "invocations/bar"
						_, err := recorder.BatchCreateTestExonerations(ctx, req)
						assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
						assert.Loosely(t, err, should.ErrLike(`requests[1]: invocation: must be either empty or equal to "invocations/foo", but got "invocations/bar"`))
					})
				})
				t.Run("test result", func(t *ftt.Test) {
					// validateTestExoneration has its own tests, so only test a few cases to make sure it is correctly integrated.
					t.Run(`unspecified`, func(t *ftt.Test) {
						req.Requests[0].TestExoneration = nil
						_, err := recorder.BatchCreateTestExonerations(ctx, req)
						assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
						assert.Loosely(t, err, should.ErrLike(`requests[0]: test_exoneration: unspecified`))
					})
					t.Run("test ID using invalid scheme", func(t *ftt.Test) {
						req.Requests[0].TestExoneration.TestIdStructured.ModuleScheme = "undefined"
						_, err := recorder.BatchCreateTestExonerations(ctx, req)
						assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
						assert.Loosely(t, err, should.ErrLike("requests[0]: test_exoneration: test_id_structured: module_scheme: scheme \"undefined\" is not a known scheme"))
					})
					t.Run("invalid test_exoneration", func(t *ftt.Test) {
						req.Requests[0].TestExoneration.TestIdStructured = nil
						_, err := recorder.BatchCreateTestExonerations(ctx, req)
						assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
						assert.Loosely(t, err, should.ErrLike("requests[0]: test_exoneration: test_id_structured: unspecified"))
					})
				})
			})
			t.Run("request ID", func(t *ftt.Test) {
				t.Run("unspecified", func(t *ftt.Test) {
					req.RequestId = ""
					_, err := recorder.BatchCreateTestExonerations(ctx, req)
					assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
					assert.Loosely(t, err, should.ErrLike("bad request: request_id: unspecified (please provide a per-request UUID to ensure idempotence)"))
				})
				t.Run("invalid", func(t *ftt.Test) {
					// non-ascii character
					req.RequestId = string(rune(244))
					_, err := recorder.BatchCreateTestExonerations(ctx, req)
					assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
					assert.Loosely(t, err, should.ErrLike("bad request: request_id: does not match"))
				})
				t.Run("unmatched request_id in requests", func(t *ftt.Test) {
					req.RequestId = "foo"
					req.Requests[0].RequestId = "bar"
					_, err := recorder.BatchCreateTestExonerations(ctx, req)
					assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
					assert.Loosely(t, err, should.ErrLike("bad request: requests[0]: request_id: must be either empty or equal"))
				})
			})
		})
		t.Run("request authorization", func(t *ftt.Test) {
			t.Run("request cannot be authorised with single update token", func(t *ftt.Test) {
				req.Requests[0].Parent = "rootInvocations/root-inv/workUnits/work-unit-1"
				req.Requests[1].Parent = "rootInvocations/root-inv/workUnits/work-unit-2"

				ctx := metadata.NewIncomingContext(ctx, metadata.Pairs(pb.UpdateTokenMetadataKey, "invalid-token"))
				_, err := recorder.BatchCreateTestExonerations(ctx, req)
				assert.That(t, err, grpccode.ShouldBe(codes.InvalidArgument))
				assert.That(t, err, should.ErrLike(`requests[1]: parent: work unit "rootInvocations/root-inv/workUnits/work-unit-2" requires a different update token to request[0]'s "rootInvocations/root-inv/workUnits/work-unit-1", but this RPC only accepts one update token`))
			})
			t.Run("invalid update token", func(t *ftt.Test) {
				ctx := metadata.NewIncomingContext(ctx, metadata.Pairs(pb.UpdateTokenMetadataKey, "invalid-token"))
				_, err := recorder.BatchCreateTestExonerations(ctx, req)
				assert.That(t, err, grpccode.ShouldBe(codes.PermissionDenied))
				assert.That(t, err, should.ErrLike(`invalid update token`))
			})
			t.Run("missing update token", func(t *ftt.Test) {
				ctx := metadata.NewIncomingContext(ctx, metadata.MD{})
				_, err := recorder.BatchCreateTestExonerations(ctx, req)
				assert.That(t, err, grpccode.ShouldBe(codes.Unauthenticated))
				assert.That(t, err, should.ErrLike(`missing update-token metadata value in the request`))
			})
			t.Run("with invocations", func(t *ftt.Test) {
				// The implementation uses a different path for legacy invocations, so verify authorisation still implemented correctly.
				req.Invocation = "invocations/u-build-1"
				for _, r := range req.Requests {
					r.Parent = ""
				}
				t.Run("invalid update token", func(t *ftt.Test) {
					ctx := metadata.NewIncomingContext(ctx, metadata.Pairs(pb.UpdateTokenMetadataKey, "invalid-token"))
					_, err := recorder.BatchCreateTestExonerations(ctx, req)
					assert.That(t, err, grpccode.ShouldBe(codes.PermissionDenied))
					assert.That(t, err, should.ErrLike(`invalid update token`))
				})
				t.Run("missing update token", func(t *ftt.Test) {
					ctx := metadata.NewIncomingContext(ctx, metadata.MD{})
					_, err := recorder.BatchCreateTestExonerations(ctx, req)
					assert.That(t, err, grpccode.ShouldBe(codes.Unauthenticated))
					assert.That(t, err, should.ErrLike(`missing update-token metadata value in the request`))
				})
			})
		})
		t.Run("parent", func(t *ftt.Test) {
			t.Run("parent not active", func(t *ftt.Test) {
				testutil.MustApply(ctx, t, spanner.UpdateMap("WorkUnits", map[string]any{
					"RootInvocationShardId": wuID2.RootInvocationShardID().RowID(),
					"WorkUnitId":            wuID2.WorkUnitID,
					"State":                 pb.WorkUnit_FINALIZING,
				}))

				_, err := recorder.BatchCreateTestExonerations(ctx, req)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.FailedPrecondition))
				assert.Loosely(t, err, should.ErrLike(`requests[1]: parent "rootInvocations/root-inv-id/workUnits/work-unit:child-2" is not active`))
			})
			t.Run("parent not found", func(t *ftt.Test) {
				testutil.MustApply(ctx, t, spanner.Delete("WorkUnits", wuID2.Key()))

				_, err := recorder.BatchCreateTestExonerations(ctx, req)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.NotFound))
				assert.Loosely(t, err, should.ErrLike(`"rootInvocations/root-inv-id/workUnits/work-unit:child-2" not found`))
			})
		})
		t.Run("with work units", func(t *ftt.Test) {
			variantHash := pbutil.VariantHash(pbutil.Variant("key", "value"))
			expectedExonerationID1 := fmt.Sprintf("%s:d:%s", variantHash, deterministicExonerationIDSuffix(ctx, req.RequestId, 0))
			expectedExonerationID2 := fmt.Sprintf("%s:d:%s", variantHash, deterministicExonerationIDSuffix(ctx, req.RequestId, 1))
			expected := []*pb.TestExoneration{
				{
					Name:             pbutil.TestExonerationName(string(wuID1.RootInvocationID), wuID1.WorkUnitID, pbutil.EncodeTestID(pbutil.ExtractBaseTestIdentifier(testID1)), expectedExonerationID1),
					TestIdStructured: testID1,
					TestId:           "://infra/junit_tests!junit:org.chromium.go.luci:ATests#A",
					Variant:          pbutil.Variant("key", "value"),
					VariantHash:      pbutil.VariantHash(pbutil.Variant("key", "value")),
					ExonerationId:    fmt.Sprintf("%s:d:%s", variantHash, deterministicExonerationIDSuffix(ctx, req.RequestId, 0)),
					ExplanationHtml:  "Unexpected pass.",
					Reason:           pb.ExonerationReason_UNEXPECTED_PASS,
				},
				{
					Name:             pbutil.TestExonerationName(string(wuID2.RootInvocationID), wuID2.WorkUnitID, pbutil.EncodeTestID(pbutil.ExtractBaseTestIdentifier(testID2)), expectedExonerationID2),
					TestIdStructured: testID2,
					TestId:           "://infra/special_junit_tests!junit:org.chromium.go.luci:BTests#B",
					Variant:          pbutil.Variant("key", "value"),
					ExonerationId:    fmt.Sprintf("%s:d:%s", variantHash, deterministicExonerationIDSuffix(ctx, req.RequestId, 1)),
					VariantHash:      pbutil.VariantHash(pbutil.Variant("key", "value")),
					ExplanationHtml:  "Unexpected pass.",
					Reason:           pb.ExonerationReason_UNEXPECTED_PASS,
				},
			}

			createExonerations := func(req *pb.BatchCreateTestExonerationsRequest, expected []*pb.TestExoneration) {
				response, err := recorder.BatchCreateTestExonerations(ctx, req)
				assert.Loosely(t, err, should.BeNil, truth.LineContext(1))

				assert.Loosely(t, len(response.TestExonerations), should.Equal(len(expected)), truth.LineContext(1))
				for i := range req.Requests {
					actual := response.TestExonerations[i]
					expected := proto.Clone(expected[i]).(*pb.TestExoneration)
					if expected.ExonerationId == "" {
						assert.Loosely(t, actual.ExonerationId, should.NotBeNil, truth.LineContext(1))
						expected.ExonerationId = actual.ExonerationId // Accept the server-assigned ID.
					}

					assert.Loosely(t, actual, should.Match(expected))

					// Now check the database.
					row, err := exonerations.Read(span.Single(ctx), actual.Name)
					assert.Loosely(t, err, should.BeNil)
					assert.Loosely(t, row, should.Match(expected))
				}
			}

			t.Run("base case (success)", func(t *ftt.Test) {
				createExonerations(req, expected)

				t.Run("idempotent", func(t *ftt.Test) {
					createExonerations(req, expected)
				})
			})
		})
		t.Run("with legacy invocation", func(t *ftt.Test) {
			invID := invocations.ID("u-build-1")
			testutil.MustApply(ctx, t, insert.Invocation(invID, pb.Invocation_ACTIVE, nil))

			tok, err := generateInvocationToken(ctx, "u-build-1")
			assert.Loosely(t, err, should.BeNil)
			ctx = metadata.NewIncomingContext(ctx, metadata.Pairs(pb.UpdateTokenMetadataKey, tok))

			req := &pb.BatchCreateTestExonerationsRequest{
				Invocation: "invocations/inv",
				Requests: []*pb.CreateTestExonerationRequest{
					{
						TestExoneration: &pb.TestExoneration{
							TestId:          "://infra/junit_tests!junit:org.chromium.go.luci:ATests#A",
							Variant:         pbutil.Variant("a", "1", "b", "2"),
							ExplanationHtml: "Unexpected pass.",
							Reason:          pb.ExonerationReason_UNEXPECTED_PASS,
						},
					},
					{
						TestExoneration: &pb.TestExoneration{
							TestId:          "b/c",
							Variant:         pbutil.Variant("a", "1", "b", "2"),
							ExplanationHtml: "Unexpected pass.",
							Reason:          pb.ExonerationReason_UNEXPECTED_PASS,
						},
					},
				},
				RequestId: "request-id",
			}
			variantHash := pbutil.VariantHash(pbutil.Variant("a", "1", "b", "2"))
			expectedExonerationID1 := fmt.Sprintf("%s:d:%s", variantHash, deterministicExonerationIDSuffix(ctx, req.RequestId, 0))
			expectedExonerationID2 := fmt.Sprintf("%s:d:%s", variantHash, deterministicExonerationIDSuffix(ctx, req.RequestId, 1))
			expected := []*pb.TestExoneration{
				{
					Name: pbutil.LegacyTestExonerationName(string(invID), "://infra/junit_tests!junit:org.chromium.go.luci:ATests#A", expectedExonerationID1),
					TestIdStructured: &pb.TestIdentifier{
						ModuleName:        "//infra/junit_tests",
						ModuleScheme:      "junit",
						ModuleVariant:     pbutil.Variant("a", "1", "b", "2"),
						ModuleVariantHash: pbutil.VariantHash(pbutil.Variant("a", "1", "b", "2")),
						CoarseName:        "org.chromium.go.luci",
						FineName:          "ATests",
						CaseName:          "A",
					},
					TestId:          "://infra/junit_tests!junit:org.chromium.go.luci:ATests#A",
					ExonerationId:   fmt.Sprintf("%s:d:%s", variantHash, deterministicExonerationIDSuffix(ctx, req.RequestId, 1)),
					Variant:         pbutil.Variant("a", "1", "b", "2"),
					VariantHash:     variantHash,
					ExplanationHtml: "Unexpected pass.",
					Reason:          pb.ExonerationReason_UNEXPECTED_PASS,
				},
				{
					Name: pbutil.LegacyTestExonerationName(string(invID), "b/c", expectedExonerationID2),
					TestIdStructured: &pb.TestIdentifier{
						ModuleName:        "legacy",
						ModuleScheme:      "legacy",
						ModuleVariant:     pbutil.Variant("a", "1", "b", "2"),
						ModuleVariantHash: pbutil.VariantHash(pbutil.Variant("a", "1", "b", "2")),
						CoarseName:        "",
						FineName:          "",
						CaseName:          "b/c",
					},
					TestId:          "b/c",
					ExonerationId:   fmt.Sprintf("%s:d:%s", variantHash, deterministicExonerationIDSuffix(ctx, req.RequestId, 1)),
					Variant:         pbutil.Variant("a", "1", "b", "2"),
					VariantHash:     variantHash,
					ExplanationHtml: "Unexpected pass.",
					Reason:          pb.ExonerationReason_UNEXPECTED_PASS,
				},
			}

			t.Run("with an non-existing invocation", func(t *ftt.Test) {
				tok, err = generateInvocationToken(ctx, "inv")
				assert.Loosely(t, err, should.BeNil)
				ctx = metadata.NewIncomingContext(ctx, metadata.Pairs(pb.UpdateTokenMetadataKey, tok))
				req.Invocation = "invocations/inv"
				for _, r := range req.Requests {
					r.Invocation = ""
				}

				_, err := recorder.BatchCreateTestExonerations(ctx, req)
				assert.Loosely(t, err, grpccode.ShouldBe(codes.NotFound))
				assert.Loosely(t, err, should.ErrLike("invocations/inv not found"))
			})
			t.Run("with no request ID", func(t *ftt.Test) {
				// This is a legacy behaviour and is valid for test result uploads to invocations only.
				req.RequestId = ""
				for _, r := range req.Requests {
					r.RequestId = ""
				}

				t.Run("success", func(t *ftt.Test) {
					_, err := recorder.BatchCreateTestExonerations(ctx, req)
					assert.Loosely(t, err, should.BeNil)
				})
				t.Run("empty in batch-level, but not in requests", func(t *ftt.Test) {
					// This error can only be triggered when using invocations, as having
					// an empty batch-level request_id is not allowed when using work units.
					req.Requests[0].RequestId = "123"
					_, err := recorder.BatchCreateTestExonerations(ctx, req)
					assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
					assert.Loosely(t, err, should.ErrLike(`bad request: requests[0]: request_id: must be either empty or equal to "", but got "123"`))
				})
			})
			t.Run("base case (success)", func(t *ftt.Test) {
				createExonerations := func(req *pb.BatchCreateTestExonerationsRequest, expected []*pb.TestExoneration) {
					response, err := recorder.BatchCreateTestExonerations(ctx, req)
					assert.Loosely(t, err, should.BeNil, truth.LineContext(1))

					assert.Loosely(t, len(response.TestExonerations), should.Equal(len(expected)), truth.LineContext(1))
					for i := range req.Requests {
						actual := response.TestExonerations[i]
						expected := proto.Clone(expected[i]).(*pb.TestExoneration)
						if expected.ExonerationId == "" {
							assert.Loosely(t, actual.ExonerationId, should.NotBeNil, truth.LineContext(1))
							expected.ExonerationId = actual.ExonerationId // Accept the server-assigned ID.
						}

						assert.Loosely(t, actual, should.Match(expected))

						// Now check the database.
						row, err := exonerations.Read(span.Single(ctx), actual.Name)
						assert.Loosely(t, err, should.BeNil)
						assert.Loosely(t, row, should.Match(expected))
					}
				}

				createExonerations(req, expected)
			})
		})
	})
}

// func TestValidateBatchCreateTestExonerationsRequest(t *testing.T) {
// 	t.Parallel()
// 	ftt.Run(`TestValidateBatchCreateTestExonerationsRequest`, t, func(t *ftt.Test) {
// 		cfg, err := config.NewCompiledServiceConfig(config.CreatePlaceHolderServiceConfig(), "revision")
// 		assert.NoErr(t, err)

// 		req := &pb.BatchCreateTestExonerationsRequest{
// 			Invocation: "invocations/inv",
// 			Requests: []*pb.CreateTestExonerationRequest{
// 				{
// 					TestExoneration: &pb.TestExoneration{
// 						TestId:          "ninja://ab/cd.ef",
// 						ExplanationHtml: "Test failed also when tried without patch.",
// 						Reason:          pb.ExonerationReason_OCCURS_ON_MAINLINE,
// 					},
// 				},
// 				{
// 					TestExoneration: &pb.TestExoneration{
// 						TestId:          "ninja://ab/cd.ef",
// 						Variant:         pbutil.Variant("a/b", "1", "c", "2"),
// 						ExplanationHtml: "Test is known to be failing on other CLs.",
// 						Reason:          pb.ExonerationReason_OCCURS_ON_OTHER_CLS,
// 					},
// 				},
// 			},
// 			RequestId: "a",
// 		}

// 		t.Run(`Valid`, func(t *ftt.Test) {
// 			err := validateBatchCreateTestExonerationsRequest(req, cfg)
// 			assert.Loosely(t, err, should.BeNil)
// 		})

// 		t.Run(`Empty`, func(t *ftt.Test) {
// 			err := validateBatchCreateTestExonerationsRequest(&pb.BatchCreateTestExonerationsRequest{}, cfg)
// 			assert.Loosely(t, err, should.ErrLike(`invocation: unspecified`))
// 		})

// 		t.Run(`Invalid invocation`, func(t *ftt.Test) {
// 			req.Invocation = "x"
// 			err := validateBatchCreateTestExonerationsRequest(req, cfg)
// 			assert.Loosely(t, err, should.ErrLike(`invocation: does not match`))
// 		})

// 		t.Run(`Invalid request id`, func(t *ftt.Test) {
// 			req.RequestId = "😃"
// 			err := validateBatchCreateTestExonerationsRequest(req, cfg)
// 			assert.Loosely(t, err, should.ErrLike(`request_id: does not match`))
// 		})

// 		t.Run(`Too many requests`, func(t *ftt.Test) {
// 			req.Requests = make([]*pb.CreateTestExonerationRequest, 1000)
// 			err := validateBatchCreateTestExonerationsRequest(req, cfg)
// 			assert.Loosely(t, err, should.ErrLike(`requests: the number of requests in the batch (1000) exceeds 500`))
// 		})

// 		t.Run(`requests too large`, func(t *ftt.Test) {
// 			req.Requests[0].Parent = strings.Repeat("a", pbutil.MaxBatchRequestSize)
// 			err := validateBatchCreateTestExonerationsRequest(req, cfg)
// 			assert.Loosely(t, err, should.ErrLike(`requests: the size of all requests is too large`))
// 		})

// 		t.Run(`Invalid sub-request`, func(t *ftt.Test) {
// 			req.Requests[0].TestExoneration.TestId = "\x01"
// 			err := validateBatchCreateTestExonerationsRequest(req, cfg)
// 			assert.Loosely(t, err, should.ErrLike(`requests[0]: test_exoneration: test_id: non-printable rune`))
// 		})

// 		t.Run(`Inconsistent invocation`, func(t *ftt.Test) {
// 			req.Requests[0].Invocation = "invocations/inconsistent"
// 			err := validateBatchCreateTestExonerationsRequest(req, cfg)
// 			assert.Loosely(t, err, should.ErrLike(`requests[0]: invocation: inconsistent with top-level invocation`))
// 		})

// 		t.Run(`Inconsistent request_id`, func(t *ftt.Test) {
// 			req.Requests[0].RequestId = "inconsistent"
// 			err := validateBatchCreateTestExonerationsRequest(req, cfg)
// 			assert.Loosely(t, err, should.ErrLike(`requests[0]: request_id: inconsistent with top-level request_id`))
// 		})
// 	})
// }

// func TestBatchCreateTestExonerations(t *testing.T) {
// 	ftt.Run(`TestBatchCreateTestExonerations`, t, func(t *ftt.Test) {
// 		ctx := testutil.SpannerTestContext(t)
// 		ctx = caching.WithEmptyProcessCache(ctx) // For config in-process cache.
// 		ctx = memory.Use(ctx)                    // For config datastore cache.

// 		err := config.SetServiceConfigForTesting(ctx, config.CreatePlaceHolderServiceConfig())
// 		assert.NoErr(t, err)

// 		recorder := newTestRecorderServer()

// 		token, err := generateInvocationToken(ctx, "inv")
// 		assert.Loosely(t, err, should.BeNil)
// 		ctx = metadata.NewIncomingContext(ctx, metadata.Pairs(pb.UpdateTokenMetadataKey, token))

// 		t.Run(`Invalid request`, func(t *ftt.Test) {
// 			req := &pb.BatchCreateTestExonerationsRequest{
// 				Invocation: "x",
// 			}
// 			_, err := recorder.BatchCreateTestExonerations(ctx, req)
// 			assert.Loosely(t, err, grpccode.ShouldBe(codes.InvalidArgument))
// 			assert.Loosely(t, err, should.ErrLike(`bad request: invocation: does not match`))
// 		})

// 		t.Run(`No invocation`, func(t *ftt.Test) {
// 			req := &pb.BatchCreateTestExonerationsRequest{
// 				Invocation: "invocations/inv",
// 			}
// 			_, err := recorder.BatchCreateTestExonerations(ctx, req)
// 			assert.Loosely(t, err, grpccode.ShouldBe(codes.NotFound))
// 			assert.Loosely(t, err, should.ErrLike(`invocations/inv not found`))
// 		})

// 		e2eTest := func(req *pb.BatchCreateTestExonerationsRequest, expected []*pb.TestExoneration) {
// 			// Insert the invocation.
// 			testutil.MustApply(ctx, t, insert.Invocation("inv", pb.Invocation_ACTIVE, nil))

// 			res, err := recorder.BatchCreateTestExonerations(ctx, req)
// 			assert.Loosely(t, err, should.BeNil)

// 			assert.Loosely(t, res.TestExonerations, should.HaveLength(len(req.Requests)))
// 			for i := range req.Requests {
// 				actual := res.TestExonerations[i]

// 				expectedDB := proto.Clone(expected[i]).(*pb.TestExoneration)
// 				proto.Merge(expectedDB, &pb.TestExoneration{
// 					Name:          pbutil.TestExonerationName("inv", expectedDB.TestId, actual.ExonerationId),
// 					ExonerationId: actual.ExonerationId, // Accept the server-assigned ID.
// 				})

// 				expectedWire := proto.Clone(expectedDB).(*pb.TestExoneration)
// 				if req.Requests[i].TestExoneration.TestIdStructured == nil {
// 					// If the request from a legacy client, expect TestVariantIdentifier
// 					// to be unset on the response.
// 					expectedWire.TestIdStructured = nil
// 				}

// 				assert.Loosely(t, actual, should.Match(expectedWire))

// 				// Now check the database.
// 				row, err := exonerations.Read(span.Single(ctx), actual.Name)
// 				assert.Loosely(t, err, should.BeNil)
// 				assert.Loosely(t, row, should.Match(expectedDB))
// 			}

// 			if req.RequestId != "" {
// 				// Test idempotency.
// 				res2, err := recorder.BatchCreateTestExonerations(ctx, req)
// 				assert.Loosely(t, err, should.BeNil)
// 				assert.Loosely(t, res2, should.Match(res))
// 			}
// 		}

// 		req := &pb.BatchCreateTestExonerationsRequest{
// 			Invocation: "invocations/inv",
// 			Requests: []*pb.CreateTestExonerationRequest{
// 				{
// 					TestExoneration: &pb.TestExoneration{
// 						TestIdStructured: &pb.TestIdentifier{
// 							ModuleName:    "//infra/junit_tests",
// 							ModuleScheme:  "junit",
// 							ModuleVariant: pbutil.Variant("key", "value"),
// 							CoarseName:    "org.chromium.go.luci",
// 							FineName:      "ATests",
// 							CaseName:      "A",
// 						},
// 						ExplanationHtml: "Unexpected pass.",
// 						Reason:          pb.ExonerationReason_UNEXPECTED_PASS,
// 					},
// 				},
// 				{
// 					TestExoneration: &pb.TestExoneration{
// 						TestIdStructured: &pb.TestIdentifier{
// 							ModuleName:    "//infra/junit_tests",
// 							ModuleScheme:  "junit",
// 							ModuleVariant: pbutil.Variant("key", "value"),
// 							CoarseName:    "org.chromium.go.luci",
// 							FineName:      "BTests",
// 							CaseName:      "B",
// 						},
// 						ExplanationHtml: "Unexpected pass.",
// 						Reason:          pb.ExonerationReason_UNEXPECTED_PASS,
// 					},
// 				},
// 			},
// 		}
// 		expected := []*pb.TestExoneration{
// 			{
// 				TestIdStructured: &pb.TestIdentifier{
// 					ModuleName:        "//infra/junit_tests",
// 					ModuleScheme:      "junit",
// 					ModuleVariant:     pbutil.Variant("key", "value"),
// 					ModuleVariantHash: pbutil.VariantHash(pbutil.Variant("key", "value")),
// 					CoarseName:        "org.chromium.go.luci",
// 					FineName:          "ATests",
// 					CaseName:          "A",
// 				},
// 				TestId:          "://infra/junit_tests!junit:org.chromium.go.luci:ATests#A",
// 				Variant:         pbutil.Variant("key", "value"),
// 				VariantHash:     pbutil.VariantHash(pbutil.Variant("key", "value")),
// 				ExplanationHtml: "Unexpected pass.",
// 				Reason:          pb.ExonerationReason_UNEXPECTED_PASS,
// 			},
// 			{
// 				TestIdStructured: &pb.TestIdentifier{
// 					ModuleName:        "//infra/junit_tests",
// 					ModuleScheme:      "junit",
// 					ModuleVariant:     pbutil.Variant("key", "value"),
// 					ModuleVariantHash: pbutil.VariantHash(pbutil.Variant("key", "value")),
// 					CoarseName:        "org.chromium.go.luci",
// 					FineName:          "BTests",
// 					CaseName:          "B",
// 				},
// 				TestId:          "://infra/junit_tests!junit:org.chromium.go.luci:BTests#B",
// 				Variant:         pbutil.Variant("key", "value"),
// 				VariantHash:     pbutil.VariantHash(pbutil.Variant("key", "value")),
// 				ExplanationHtml: "Unexpected pass.",
// 				Reason:          pb.ExonerationReason_UNEXPECTED_PASS,
// 			},
// 		}

// 		t.Run(`Without request id, e2e`, func(t *ftt.Test) {
// 			e2eTest(req, expected)
// 		})
// 		t.Run(`With request id, e2e`, func(t *ftt.Test) {
// 			req.RequestId = "request id"
// 			e2eTest(req, expected)
// 		})

// 		t.Run(`Legacy uploader`, func(t *ftt.Test) {
// 			req := &pb.BatchCreateTestExonerationsRequest{
// 				Invocation: "invocations/inv",
// 				Requests: []*pb.CreateTestExonerationRequest{
// 					{
// 						TestExoneration: &pb.TestExoneration{
// 							TestId:          "://infra/junit_tests!junit:org.chromium.go.luci:ATests#A",
// 							Variant:         pbutil.Variant("a", "1", "b", "2"),
// 							ExplanationHtml: "Unexpected pass.",
// 							Reason:          pb.ExonerationReason_UNEXPECTED_PASS,
// 						},
// 					},
// 					{
// 						TestExoneration: &pb.TestExoneration{
// 							TestId:          "b/c",
// 							Variant:         pbutil.Variant("a", "1", "b", "2"),
// 							ExplanationHtml: "Unexpected pass.",
// 							Reason:          pb.ExonerationReason_UNEXPECTED_PASS,
// 						},
// 					},
// 				},
// 			}
// 			expected := []*pb.TestExoneration{
// 				{
// 					TestIdStructured: &pb.TestIdentifier{
// 						ModuleName:        "//infra/junit_tests",
// 						ModuleScheme:      "junit",
// 						ModuleVariant:     pbutil.Variant("a", "1", "b", "2"),
// 						ModuleVariantHash: pbutil.VariantHash(pbutil.Variant("a", "1", "b", "2")),
// 						CoarseName:        "org.chromium.go.luci",
// 						FineName:          "ATests",
// 						CaseName:          "A",
// 					},
// 					TestId:          "://infra/junit_tests!junit:org.chromium.go.luci:ATests#A",
// 					Variant:         pbutil.Variant("a", "1", "b", "2"),
// 					VariantHash:     pbutil.VariantHash(pbutil.Variant("a", "1", "b", "2")),
// 					ExplanationHtml: "Unexpected pass.",
// 					Reason:          pb.ExonerationReason_UNEXPECTED_PASS,
// 				},
// 				{
// 					TestIdStructured: &pb.TestIdentifier{
// 						ModuleName:        "legacy",
// 						ModuleScheme:      "legacy",
// 						ModuleVariant:     pbutil.Variant("a", "1", "b", "2"),
// 						ModuleVariantHash: pbutil.VariantHash(pbutil.Variant("a", "1", "b", "2")),
// 						CoarseName:        "",
// 						FineName:          "",
// 						CaseName:          "b/c",
// 					},
// 					TestId:          "b/c",
// 					Variant:         pbutil.Variant("a", "1", "b", "2"),
// 					VariantHash:     pbutil.VariantHash(pbutil.Variant("a", "1", "b", "2")),
// 					ExplanationHtml: "Unexpected pass.",
// 					Reason:          pb.ExonerationReason_UNEXPECTED_PASS,
// 				},
// 			}

// 			t.Run(`Without request id, e2e`, func(t *ftt.Test) {
// 				e2eTest(req, expected)
// 			})
// 			t.Run(`With request id, e2e`, func(t *ftt.Test) {
// 				req.RequestId = "request id"
// 				e2eTest(req, expected)
// 			})
// 		})
// 	})
// }
