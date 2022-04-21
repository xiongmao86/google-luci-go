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

package execute

import (
	"context"
	"testing"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"

	"go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/api/recipe/v1"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestComputeRetries(t *testing.T) {
	Convey("ComputeRetries", t, func() {
		ctx := context.Background()
		execState := &tryjob.ExecutionState{
			Requirement: &tryjob.Requirement{
				Definitions: []*tryjob.Definition{
					makeDefinition("builder-one", true),
					makeDefinition("builder-two", true),
					makeDefinition("builder-three", false),
				},
			},
			Executions: []*tryjob.ExecutionState_Execution{
				{
					Attempts: []*tryjob.ExecutionState_Execution_Attempt{
						{
							TryjobId: 101,
							Status:   tryjob.Status_PENDING,
						},
					},
				},
				{
					Attempts: []*tryjob.ExecutionState_Execution_Attempt{
						{
							TryjobId: 201,
							Status:   tryjob.Status_PENDING,
						},
					},
				},
				{
					Attempts: []*tryjob.ExecutionState_Execution_Attempt{
						{
							TryjobId: 301,
							Status:   tryjob.Status_PENDING,
						},
					},
				},
			},
		}

		Convey("with no retry config", func() {
			Convey("with no failed tryjobs", func() {
				So(func() { computeRetries(ctx, execState, []*tryjob.Tryjob{}) }, ShouldPanicLike, "called with zero failed tryjobs")
			})
			Convey("with failed experimental", func() {
				failedTryjobs := []*tryjob.Tryjob{
					{
						ID:         301,
						ExternalID: tryjob.MustBuildbucketID("host.com", 301),
						Result: &tryjob.Result{
							Status: tryjob.Result_FAILED_TRANSIENTLY,
						},
						Status: tryjob.Status_ENDED,
					},
				}
				retries := computeRetries(ctx, execState, failedTryjobs)
				So(retries, ShouldHaveLength, 0)
				So(execState.Status, ShouldNotEqual, tryjob.ExecutionState_FAILED)
			})
			Convey("with failed critical", func() {
				failedTryjobs := []*tryjob.Tryjob{
					{
						ID:         101,
						ExternalID: tryjob.MustBuildbucketID("host.com", 101),
						Result: &tryjob.Result{
							Status: tryjob.Result_FAILED_TRANSIENTLY,
						},
						Status: tryjob.Status_ENDED,
					},
				}
				retries := computeRetries(ctx, execState, failedTryjobs)
				So(retries, ShouldHaveLength, 0)
				So(execState.Status, ShouldEqual, tryjob.ExecutionState_FAILED)
				So(execState.FailureReason, ShouldContainSubstring, "Failed Tryjobs:")
				So(execState.FailureReason, ShouldContainSubstring, failedTryjobs[0].ExternalID.MustURL())
			})
		})
		Convey("with retry config", func() {
			execState.Requirement.RetryConfig = &config.Verifiers_Tryjob_RetryConfig{
				SingleQuota:            2,
				GlobalQuota:            3,
				FailureWeight:          3,
				TransientFailureWeight: 1,
				TimeoutWeight:          2,
			}
			Convey("quota", func() {
				Convey("for single execution exceeded", func() {
					failedTryjobs := makeFailedTryjobs(101)
					retries := computeRetries(ctx, execState, failedTryjobs)
					So(execState.FailureReason, ShouldEqual, "")
					So(retries, ShouldHaveLength, 1)

					addAttempt(execState.Executions[0])

					failedTryjobs = makeFailedTryjobs(102)
					retries = computeRetries(ctx, execState, failedTryjobs)
					So(execState.FailureReason, ShouldEqual, "")
					So(retries, ShouldHaveLength, 1)

					addAttempt(execState.Executions[0])

					failedTryjobs = makeFailedTryjobs(103)
					retries = computeRetries(ctx, execState, failedTryjobs)
					So(retries, ShouldHaveLength, 0)
					So(execState.FailureReason, ShouldContainSubstring, "Failed Tryjobs:")
					So(execState.FailureReason, ShouldContainSubstring, failedTryjobs[0].ExternalID.MustURL())
					So(execState.Status, ShouldEqual, tryjob.ExecutionState_FAILED)
				})
				Convey("for whole run exceeded", func() {
					failedTryjobs := makeFailedTryjobs(101)
					retries := computeRetries(ctx, execState, failedTryjobs)
					So(retries, ShouldHaveLength, 1)

					addAttempt(execState.Executions[0])

					failedTryjobs = makeFailedTryjobs(201)
					retries = computeRetries(ctx, execState, failedTryjobs)
					So(retries, ShouldHaveLength, 1)

					addAttempt(execState.Executions[1])

					failedTryjobs = makeFailedTryjobs(202)
					retries = computeRetries(ctx, execState, failedTryjobs)
					So(retries, ShouldHaveLength, 1)

					addAttempt(execState.Executions[1])

					failedTryjobs = makeFailedTryjobs(102)
					retries = computeRetries(ctx, execState, failedTryjobs)
					So(retries, ShouldHaveLength, 0)
					So(execState.FailureReason, ShouldContainSubstring, "Failed Tryjobs:")
					So(execState.FailureReason, ShouldContainSubstring, failedTryjobs[0].ExternalID.MustURL())
					So(execState.Status, ShouldEqual, tryjob.ExecutionState_FAILED)
				})
				Convey("reused run does not cause exceeding", func() {
					// Same as above, but the first attempt of the second
					// execution is a reused tryjob
					execState.Executions[1].Attempts[0].Reused = true

					failedTryjobs := makeFailedTryjobs(101)
					retries := computeRetries(ctx, execState, failedTryjobs)
					So(retries, ShouldHaveLength, 1)

					addAttempt(execState.Executions[0])

					failedTryjobs = makeFailedTryjobs(201)
					retries = computeRetries(ctx, execState, failedTryjobs)
					So(retries, ShouldHaveLength, 1)

					addAttempt(execState.Executions[1])

					failedTryjobs = makeFailedTryjobs(202)
					retries = computeRetries(ctx, execState, failedTryjobs)
					So(retries, ShouldHaveLength, 1)

					addAttempt(execState.Executions[1])

					failedTryjobs = makeFailedTryjobs(102)
					retries = computeRetries(ctx, execState, failedTryjobs)
					So(retries, ShouldHaveLength, 1)
					So(execState.Status, ShouldNotEqual, tryjob.ExecutionState_FAILED)
				})
			})
			Convey("with retry-denied porperty output", func() {
				Convey("on critical", func() {
					failedTryjobs := makeFailedTryjobs(101)
					failedTryjobs[0].Result.Output = &recipe.Output{Retry: recipe.Output_OUTPUT_RETRY_DENIED}
					retries := computeRetries(ctx, execState, failedTryjobs)
					So(retries, ShouldHaveLength, 0)
					So(execState.FailureReason, ShouldContainSubstring, "Failed Tryjobs:")
					So(execState.FailureReason, ShouldContainSubstring, failedTryjobs[0].ExternalID.MustURL())
					So(execState.Status, ShouldEqual, tryjob.ExecutionState_FAILED)
				})
				Convey("on experimental", func() {
					failedTryjobs := makeFailedTryjobs(301)
					failedTryjobs[0].Result.Output = &recipe.Output{Retry: recipe.Output_OUTPUT_RETRY_DENIED}
					retries := computeRetries(ctx, execState, failedTryjobs)
					So(retries, ShouldHaveLength, 0)
					So(execState.FailureReason, ShouldEqual, "")
					So(execState.Status, ShouldNotEqual, tryjob.ExecutionState_FAILED)
				})
			})
			Convey("partial update only", func() {
				failedTryjobs := makeFailedTryjobs(101, 404, 505, 506)
				retries := computeRetries(ctx, execState, failedTryjobs)
				So(execState.Status, ShouldNotEqual, tryjob.ExecutionState_FAILED)
				So(execState.FailureReason, ShouldEqual, "")
				So(retries, ShouldHaveLength, 1)
				for k, v := range retries {
					So(k, ShouldResembleProto, makeDefinition("builder-one", true))
					So(v, ShouldResembleProto, &tryjob.ExecutionState_Execution{
						Attempts: []*tryjob.ExecutionState_Execution_Attempt{
							{
								TryjobId: 101,
								Status:   tryjob.Status_ENDED,
								Result: &tryjob.Result{
									Status: tryjob.Result_FAILED_TRANSIENTLY,
								},
							},
						},
						UsedQuota: 1,
					})
				}
			})
			Convey("manual cancellation", func() {
				failedTryjobs := makeFailedTryjobs(101)
				failedTryjobs[0].Status = tryjob.Status_CANCELLED

				retries := computeRetries(ctx, execState, failedTryjobs)
				So(retries, ShouldHaveLength, 1)
				for k, v := range retries {
					So(k, ShouldResembleProto, makeDefinition("builder-one", true))
					So(v, ShouldResembleProto, &tryjob.ExecutionState_Execution{
						Attempts: []*tryjob.ExecutionState_Execution_Attempt{
							{
								TryjobId: 101,
								Status:   tryjob.Status_CANCELLED,
								Result: &tryjob.Result{
									Status: tryjob.Result_FAILED_TRANSIENTLY,
								},
							},
						},
						UsedQuota: 1,
					})
				}
			})
			Convey("retries contains expected map", func() {
				failedTryjobs := makeFailedTryjobs(101)
				retries := computeRetries(ctx, execState, failedTryjobs)
				So(retries, ShouldHaveLength, 1)
				for k, v := range retries {
					So(k, ShouldResembleProto, makeDefinition("builder-one", true))
					So(v, ShouldResembleProto, &tryjob.ExecutionState_Execution{
						Attempts: []*tryjob.ExecutionState_Execution_Attempt{
							{
								TryjobId: 101,
								Status:   tryjob.Status_ENDED,
								Result: &tryjob.Result{
									Status: tryjob.Result_FAILED_TRANSIENTLY,
								},
							},
						},
						UsedQuota: 1,
					})
				}
			})
		})
	})

}

func makeDefinition(builder string, critical bool) *tryjob.Definition {
	return &tryjob.Definition{
		Backend: &tryjob.Definition_Buildbucket_{
			Buildbucket: &tryjob.Definition_Buildbucket{
				Host: "test.com",
				Builder: &buildbucketpb.BuilderID{
					Project: "test",
					Bucket:  "bucket",
					Builder: builder,
				},
			},
		},
		Critical: critical,
	}
}

func addAttempt(exec *tryjob.ExecutionState_Execution) {
	var prevTryjobId int64
	if len(exec.Attempts) > 0 {
		prevTryjobId = exec.Attempts[len(exec.Attempts)-1].TryjobId
	}
	exec.Attempts = append(exec.Attempts, &tryjob.ExecutionState_Execution_Attempt{
		TryjobId: prevTryjobId + 1,
		Status:   tryjob.Status_PENDING,
	})
}

func makeFailedTryjobs(ids ...int64) []*tryjob.Tryjob {
	ret := make([]*tryjob.Tryjob, len(ids))
	for i, id := range ids {
		ret[i] = &tryjob.Tryjob{
			ID:         common.TryjobID(id),
			ExternalID: tryjob.MustBuildbucketID("host.com", id),
			Result: &tryjob.Result{
				Status: tryjob.Result_FAILED_TRANSIENTLY,
			},
			Status: tryjob.Status_ENDED,
		}
	}
	return ret
}
