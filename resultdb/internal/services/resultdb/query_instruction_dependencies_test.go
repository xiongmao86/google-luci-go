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

package resultdb

import (
	"testing"

	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"

	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/internal/testutil/insert"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/resultdb/rdbperms"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestValidateQueryInstructionDependenciesRequest(t *testing.T) {
	Convey("Validate Query Instruction Dependencies", t, func() {
		Convey("Empty name", func() {
			req := &pb.QueryInstructionDependenciesRequest{}
			_, _, _, err := validateQueryInstructionDependenciesRequest(req)
			So(err, ShouldErrLike, "unspecified")
		})
		Convey("Invalid name", func() {
			req := &pb.QueryInstructionDependenciesRequest{
				Name: "some invalid name",
			}
			_, _, _, err := validateQueryInstructionDependenciesRequest(req)
			So(err, ShouldErrLike, "does not match")
		})
		Convey("Max depth > 10", func() {
			req := &pb.QueryInstructionDependenciesRequest{
				Name:  "invocations/build-8888/instructions/a_simple_instruction",
				Limit: 11,
			}
			_, _, _, err := validateQueryInstructionDependenciesRequest(req)
			So(err, ShouldErrLike, "only up to 10 dependencies can be returned")
		})
		Convey("Max depth is negative", func() {
			req := &pb.QueryInstructionDependenciesRequest{
				Name:  "invocations/build-8888/instructions/a_simple_instruction",
				Limit: -1,
			}
			_, _, _, err := validateQueryInstructionDependenciesRequest(req)
			So(err, ShouldErrLike, "limit must be a non-negative integer")
		})

		Convey("Unspecified target", func() {
			req := &pb.QueryInstructionDependenciesRequest{
				Name: "invocations/build-8888/instructions/a_simple_instruction",
			}
			_, _, _, err := validateQueryInstructionDependenciesRequest(req)
			So(err, ShouldErrLike, "unspecified target")
		})

		Convey("Unspecified max depth should set to 5", func() {
			req := &pb.QueryInstructionDependenciesRequest{
				Name:   "invocations/build-8888/instructions/a_simple_instruction",
				Target: pb.InstructionTarget_LOCAL,
			}
			invocationID, instructionID, maxDepth, err := validateQueryInstructionDependenciesRequest(req)
			So(err, ShouldBeNil)
			So(invocationID, ShouldEqual, invocations.ID("build-8888"))
			So(instructionID, ShouldEqual, "a_simple_instruction")
			So(maxDepth, ShouldEqual, 5)
		})

		Convey("Valid request", func() {
			req := &pb.QueryInstructionDependenciesRequest{
				Name:   "invocations/build-8888/instructions/a_simple_instruction",
				Limit:  3,
				Target: pb.InstructionTarget_LOCAL,
			}
			invocationID, instructionID, maxDepth, err := validateQueryInstructionDependenciesRequest(req)
			So(err, ShouldBeNil)
			So(invocationID, ShouldEqual, invocations.ID("build-8888"))
			So(instructionID, ShouldEqual, "a_simple_instruction")
			So(maxDepth, ShouldEqual, 3)
		})
	})
}

func TestQueryInstructionDependencies(t *testing.T) {
	Convey(`QueryInstructionDependencies`, t, func() {
		ctx := auth.WithState(testutil.SpannerTestContext(t), &authtest.FakeState{
			Identity: "user:someone@example.com",
			IdentityPermissions: []authtest.RealmPermission{
				{Realm: "testproject:testrealm", Permission: rdbperms.PermGetInstruction},
			},
		})
		srv := newTestResultDBService()

		Convey(`Permission denied`, func() {
			testutil.MustApply(ctx,
				insert.Invocation("build-12345", pb.Invocation_ACTIVE, map[string]any{"Realm": "secretproject:testrealm"}),
			)
			req := &pb.QueryInstructionDependenciesRequest{
				Name:   "invocations/build-12345/instructions/test_instruction",
				Target: pb.InstructionTarget_LOCAL,
			}
			_, err := srv.QueryInstructionDependencies(ctx, req)
			So(err, ShouldBeRPCPermissionDenied)
		})

		Convey(`Invalid name`, func() {
			req := &pb.QueryInstructionDependenciesRequest{Name: "Some invalid name"}
			_, err := srv.QueryInstructionDependencies(ctx, req)
			So(err, ShouldBeRPCInvalidArgument)
		})

		Convey(`Get instruction`, func() {
			// Insert invocations.
			testutil.MustApply(ctx,
				insert.Invocation("build-12345", pb.Invocation_FINALIZED, map[string]any{
					"Realm": "testproject:testrealm",
					"Instructions": spanutil.Compress(pbutil.MustMarshal(&pb.Instructions{
						Instructions: []*pb.Instruction{
							{
								Id:   "my_instruction",
								Type: pb.InstructionType_TEST_RESULT_INSTRUCTION,
								TargetedInstructions: []*pb.TargetedInstruction{
									{
										Targets: []pb.InstructionTarget{
											pb.InstructionTarget_LOCAL,
										},
										Content: "this content",
									},
								},
							},
							{
								Id:   "instruction_that_depends_on_a_restricted_invocation",
								Type: pb.InstructionType_TEST_RESULT_INSTRUCTION,
								TargetedInstructions: []*pb.TargetedInstruction{
									{
										Targets: []pb.InstructionTarget{
											pb.InstructionTarget_LOCAL,
										},
										Dependencies: []*pb.InstructionDependency{
											{
												InvocationId:  "build-restricted",
												InstructionId: "my_instruction",
											},
										},
									},
								},
							},
							{
								Id:   "instruction_cycle_1",
								Type: pb.InstructionType_STEP_INSTRUCTION,
								TargetedInstructions: []*pb.TargetedInstruction{
									{
										Targets: []pb.InstructionTarget{
											pb.InstructionTarget_LOCAL,
										},
										Dependencies: []*pb.InstructionDependency{
											{
												InvocationId:  "build-12346",
												InstructionId: "instruction_cycle_2",
											},
										},
										Content: "cycle 1",
									},
								},
							},
							{
								Id:   "instruction_dep_not_found",
								Type: pb.InstructionType_STEP_INSTRUCTION,
								TargetedInstructions: []*pb.TargetedInstruction{
									{
										Targets: []pb.InstructionTarget{
											pb.InstructionTarget_LOCAL,
										},
										Dependencies: []*pb.InstructionDependency{
											{
												InvocationId:  "build-12345",
												InstructionId: "non_existing_instruction",
											},
										},
									},
								},
							},
							{
								Id:   "instruction_depending_on_non_step_instruction",
								Type: pb.InstructionType_TEST_RESULT_INSTRUCTION,
								TargetedInstructions: []*pb.TargetedInstruction{
									{
										Targets: []pb.InstructionTarget{
											pb.InstructionTarget_LOCAL,
										},
										Dependencies: []*pb.InstructionDependency{
											{
												InvocationId:  "build-12345",
												InstructionId: "my_instruction",
											},
										},
									},
								},
							},
							{
								Id:   "instruction_1",
								Type: pb.InstructionType_TEST_RESULT_INSTRUCTION,
								TargetedInstructions: []*pb.TargetedInstruction{
									{
										Targets: []pb.InstructionTarget{
											pb.InstructionTarget_LOCAL,
										},
										Dependencies: []*pb.InstructionDependency{
											{
												InvocationId:  "build-12346",
												InstructionId: "instruction_2",
											},
										},
									},
								},
							},
						},
					})),
				}),
				insert.Invocation("build-12346", pb.Invocation_FINALIZED, map[string]any{
					"Realm": "testproject:testrealm",
					"Instructions": spanutil.Compress(pbutil.MustMarshal(&pb.Instructions{
						Instructions: []*pb.Instruction{
							{
								Id:   "instruction_cycle_2",
								Type: pb.InstructionType_STEP_INSTRUCTION,
								TargetedInstructions: []*pb.TargetedInstruction{
									{
										Targets: []pb.InstructionTarget{
											pb.InstructionTarget_LOCAL,
										},
										Dependencies: []*pb.InstructionDependency{
											{
												InvocationId:  "build-12345",
												InstructionId: "instruction_cycle_1",
											},
										},
										Content: "cycle 2",
									},
								},
							},
							{
								Id:   "instruction_2",
								Type: pb.InstructionType_STEP_INSTRUCTION,
								TargetedInstructions: []*pb.TargetedInstruction{
									{
										Targets: []pb.InstructionTarget{
											pb.InstructionTarget_LOCAL,
										},
										Dependencies: []*pb.InstructionDependency{
											{
												InvocationId:  "build-12346",
												InstructionId: "instruction_3",
											},
										},
										Content: "content of instruction 2",
									},
								},
							},
							{
								Id:   "instruction_3",
								Type: pb.InstructionType_STEP_INSTRUCTION,
								TargetedInstructions: []*pb.TargetedInstruction{
									{
										Targets: []pb.InstructionTarget{
											pb.InstructionTarget_LOCAL,
										},
										Dependencies: []*pb.InstructionDependency{
											{
												InvocationId:  "build-12346",
												InstructionId: "instruction_4",
											},
										},
										Content: "content of instruction 3",
									},
								},
							},
							{
								Id:   "instruction_4",
								Type: pb.InstructionType_STEP_INSTRUCTION,
								TargetedInstructions: []*pb.TargetedInstruction{
									{
										Targets: []pb.InstructionTarget{
											pb.InstructionTarget_LOCAL,
										},
										Content: "content of instruction 4",
									},
									{
										Targets: []pb.InstructionTarget{
											pb.InstructionTarget_REMOTE,
										},
										Content: "Some other instruction",
									},
								},
							},
						},
					})),
				}),
				insert.Invocation("build-restricted", pb.Invocation_FINALIZED, map[string]any{
					"Realm": "secretproject:testrealm",
				}),
			)
			Convey("Invocation not found", func() {
				req := &pb.QueryInstructionDependenciesRequest{
					Name:   "invocations/build-xxx/instructions/test_instruction",
					Target: pb.InstructionTarget_LOCAL,
				}
				_, err := srv.QueryInstructionDependencies(ctx, req)
				So(err, ShouldBeRPCNotFound)
			})

			Convey("Instruction not found", func() {
				req := &pb.QueryInstructionDependenciesRequest{
					Name:   "invocations/build-12345/instructions/not_found",
					Target: pb.InstructionTarget_LOCAL,
				}
				_, err := srv.QueryInstructionDependencies(ctx, req)
				So(err, ShouldBeRPCNotFound)
			})

			Convey("Target not found", func() {
				req := &pb.QueryInstructionDependenciesRequest{
					Name:   "invocations/build-12345/instructions/my_instruction",
					Target: pb.InstructionTarget_REMOTE,
				}
				_, err := srv.QueryInstructionDependencies(ctx, req)
				So(err, ShouldBeRPCNotFound)
			})

			Convey("No dependency", func() {
				req := &pb.QueryInstructionDependenciesRequest{
					Name:   "invocations/build-12345/instructions/my_instruction",
					Target: pb.InstructionTarget_LOCAL,
				}
				res, err := srv.QueryInstructionDependencies(ctx, req)
				So(err, ShouldBeNil)
				So(res, ShouldResembleProto, &pb.QueryInstructionDependenciesResponse{
					Nodes: []*pb.InstructionDependencyNode{},
				})
			})

			Convey("Instruction the depends on a restricted invocation", func() {
				req := &pb.QueryInstructionDependenciesRequest{
					Name:   "invocations/build-12345/instructions/instruction_that_depends_on_a_restricted_invocation",
					Target: pb.InstructionTarget_LOCAL,
				}
				res, err := srv.QueryInstructionDependencies(ctx, req)
				So(err, ShouldBeNil)
				So(res, ShouldResembleProto, &pb.QueryInstructionDependenciesResponse{
					Nodes: []*pb.InstructionDependencyNode{
						{
							InstructionName: "invocations/build-restricted/instructions/my_instruction",
							Error:           "Permission denied",
						},
					},
				})
			})

			Convey("Dependency cycle", func() {
				req := &pb.QueryInstructionDependenciesRequest{
					Name:   "invocations/build-12345/instructions/instruction_cycle_1",
					Target: pb.InstructionTarget_LOCAL,
				}
				res, err := srv.QueryInstructionDependencies(ctx, req)
				So(err, ShouldBeNil)
				So(res, ShouldResembleProto, &pb.QueryInstructionDependenciesResponse{
					Nodes: []*pb.InstructionDependencyNode{
						{
							InstructionName: "invocations/build-12346/instructions/instruction_cycle_2",
							Content:         "cycle 2",
						},
						{
							InstructionName: "invocations/build-12345/instructions/instruction_cycle_1",
							Error:           "Dependency cycle detected",
						},
					},
				})
			})

			Convey("Dependency target not found", func() {
				req := &pb.QueryInstructionDependenciesRequest{
					Name:   "invocations/build-12345/instructions/instruction_dep_not_found",
					Target: pb.InstructionTarget_LOCAL,
				}
				res, err := srv.QueryInstructionDependencies(ctx, req)
				So(err, ShouldBeNil)
				So(res, ShouldResembleProto, &pb.QueryInstructionDependenciesResponse{
					Nodes: []*pb.InstructionDependencyNode{
						{
							InstructionName: "invocations/build-12345/instructions/non_existing_instruction",
							Error:           "Targeted instruction not found",
						},
					},
				})
			})

			Convey("Dependency on a non-step instruction", func() {
				req := &pb.QueryInstructionDependenciesRequest{
					Name:   "invocations/build-12345/instructions/instruction_depending_on_non_step_instruction",
					Target: pb.InstructionTarget_LOCAL,
				}
				res, err := srv.QueryInstructionDependencies(ctx, req)
				So(err, ShouldBeNil)
				So(res, ShouldResembleProto, &pb.QueryInstructionDependenciesResponse{
					Nodes: []*pb.InstructionDependencyNode{
						{
							InstructionName: "invocations/build-12345/instructions/my_instruction",
							Error:           "An instruction can only depend on a step instruction",
						},
					},
				})
			})

			Convey("Dependency chain should stop with limit", func() {
				req := &pb.QueryInstructionDependenciesRequest{
					Name:   "invocations/build-12345/instructions/instruction_1",
					Target: pb.InstructionTarget_LOCAL,
					Limit:  2,
				}
				res, err := srv.QueryInstructionDependencies(ctx, req)
				So(err, ShouldBeNil)
				So(res, ShouldResembleProto, &pb.QueryInstructionDependenciesResponse{
					Nodes: []*pb.InstructionDependencyNode{
						{
							InstructionName: "invocations/build-12346/instructions/instruction_2",
							Content:         "content of instruction 2",
						},
						{
							InstructionName: "invocations/build-12346/instructions/instruction_3",
							Content:         "content of instruction 3",
						},
					},
				})
			})

			Convey("Full instruction chain", func() {
				req := &pb.QueryInstructionDependenciesRequest{
					Name:   "invocations/build-12345/instructions/instruction_1",
					Target: pb.InstructionTarget_LOCAL,
				}
				res, err := srv.QueryInstructionDependencies(ctx, req)
				So(err, ShouldBeNil)
				So(res, ShouldResembleProto, &pb.QueryInstructionDependenciesResponse{
					Nodes: []*pb.InstructionDependencyNode{
						{
							InstructionName: "invocations/build-12346/instructions/instruction_2",
							Content:         "content of instruction 2",
						},
						{
							InstructionName: "invocations/build-12346/instructions/instruction_3",
							Content:         "content of instruction 3",
						},
						{
							InstructionName: "invocations/build-12346/instructions/instruction_4",
							Content:         "content of instruction 4",
						},
					},
				})
			})
		})
	})
}
