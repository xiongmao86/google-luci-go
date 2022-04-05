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
	"testing"

	"go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/tryjob"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestCanRetry(t *testing.T) {
	Convey("CanRetry", t, func() {
		state := &tryjob.ExecutionState{
			Requirement: &tryjob.Requirement{
				RetryConfig: &config.Verifiers_Tryjob_RetryConfig{
					SingleQuota: 2,
					GlobalQuota: 2,
				},
			},
		}
		tryjobIds := common.TryjobIDs{1234}
		Convey("returns false", func() {
			Convey("when single quota is exceeded", func() {
				state.Executions = []*tryjob.ExecutionState_Execution{
					{
						Attempts: []*tryjob.ExecutionState_Execution_Attempt{
							{
								TryjobId: 1233,
								Status:   tryjob.Status_ENDED,
								Result: &tryjob.Result{
									Status: tryjob.Result_FAILED_TRANSIENTLY,
								},
							},
							{
								TryjobId: 1234,
								Status:   tryjob.Status_ENDED,
								Result: &tryjob.Result{
									Status: tryjob.Result_FAILED_TRANSIENTLY,
								},
							},
						},
						UsedQuota: 2,
					},
				}
			})
			Convey("when global quota is exceeded", func() {
				state.Executions = []*tryjob.ExecutionState_Execution{
					{
						Attempts: []*tryjob.ExecutionState_Execution_Attempt{
							{
								TryjobId: 1233,
								Status:   tryjob.Status_ENDED,
								Result: &tryjob.Result{
									Status: tryjob.Result_FAILED_TRANSIENTLY,
								},
							},
						},
						UsedQuota: 1,
					},
					{
						Attempts: []*tryjob.ExecutionState_Execution_Attempt{
							{
								TryjobId: 1234,
								Status:   tryjob.Status_ENDED,
								Result: &tryjob.Result{
									Status: tryjob.Result_FAILED_TRANSIENTLY,
								},
							},
						},
						UsedQuota: 1},
				}
			})
			So(canRetry(state, tryjobIds), ShouldBeFalse)
		})
		Convey("returns true", func() {
			state.Executions = []*tryjob.ExecutionState_Execution{
				{
					Attempts: []*tryjob.ExecutionState_Execution_Attempt{
						{
							TryjobId: 1234,
							Status:   tryjob.Status_ENDED,
							Result: &tryjob.Result{
								Status: tryjob.Result_FAILED_TRANSIENTLY,
							},
						},
					},
					UsedQuota: 1},
			}
			So(canRetry(state, tryjobIds), ShouldBeTrue)
		})

		Convey("panics", func() {
			Convey("when given an empty slice", func() {
				panicker := func() {
					canRetry(state, common.TryjobIDs{})
				}
				So(panicker, ShouldPanicLike, "zero failed tryjobs")
			})
		})
	})
}
