// Copyright 2023 The LUCI Authors.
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

package swarming

import (
	"context"
	"math/rand"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/data/rand/mathrand"
	"go.chromium.org/luci/common/data/stringset"

	. "github.com/smartystreets/goconvey/convey"

	"go.chromium.org/luci/swarming/client/swarming/swarmingtest"
	swarmingv2 "go.chromium.org/luci/swarming/proto/api_v2"
)

func TestWaitOne(t *testing.T) {
	t.Parallel()

	Convey("With context", t, func() {
		sleeps := 0
		contextTimeout := 2 * time.Hour
		ctx := mockContext("", &sleeps, &contextTimeout)

		const doneTaskID = "done"
		const doneLaterID = "later"
		const doneNever = "never"
		const fatalTaskID = "fatal"
		const transientTaskID = "transient"
		const wrongTaskID = "wrong"

		callAttempt := 0

		client := swarmingtest.Client{
			TaskResultMock: func(ctx context.Context, taskID string, perf bool) (*swarmingv2.TaskResultResponse, error) {
				callAttempt += 1
				state := swarmingv2.TaskState_PENDING
				switch {
				case taskID == doneTaskID:
					state = swarmingv2.TaskState_COMPLETED
				case taskID == doneLaterID && clock.Since(ctx, testclock.TestRecentTimeUTC) > time.Hour:
					state = swarmingv2.TaskState_COMPLETED
				case taskID == fatalTaskID:
					return nil, status.Errorf(codes.PermissionDenied, "boo")
				case taskID == transientTaskID:
					if callAttempt <= 100 {
						return nil, status.Errorf(codes.Internal, "boo")
					}
					state = swarmingv2.TaskState_COMPLETED
				case taskID == wrongTaskID:
					return &swarmingv2.TaskResultResponse{
						TaskId: "incorrect",
						State:  swarmingv2.TaskState_COMPLETED,
					}, nil
				}
				return &swarmingv2.TaskResultResponse{
					TaskId: taskID,
					State:  state,
				}, nil
			},
		}

		Convey("Done with no waiting", func() {
			res, err := WaitOne(ctx, &client, doneTaskID, false)
			So(err, ShouldBeNil)
			So(res, ShouldNotBeNil)
			So(sleeps, ShouldEqual, 0)
		})

		Convey("Done with waiting", func() {
			res, err := WaitOne(ctx, &client, doneLaterID, false)
			So(err, ShouldBeNil)
			So(res, ShouldNotBeNil)
			So(sleeps, ShouldEqual, 254) // ~= 1h / 15s sans ramp up and random
		})

		Convey("Context canceled while waiting", func() {
			res, err := WaitOne(ctx, &client, doneNever, false)
			So(err, ShouldEqual, context.Canceled)
			So(res, ShouldBeNil)
			So(sleeps, ShouldEqual, 459) // ~= 2h / 15s sans ramp up and random
		})

		Convey("RPC failure: fatal", func() {
			res, err := WaitOne(ctx, &client, fatalTaskID, false)
			So(status.Code(err), ShouldEqual, codes.PermissionDenied)
			So(res, ShouldBeNil)
			So(sleeps, ShouldEqual, 0)
		})

		Convey("RPC failure: transient", func() {
			res, err := WaitOne(ctx, &client, transientTaskID, false)
			So(err, ShouldBeNil)
			So(res, ShouldNotBeNil)
			So(sleeps, ShouldEqual, 100)
		})

		Convey("Wrong task ID", func() {
			res, err := WaitOne(ctx, &client, wrongTaskID, false)
			So(status.Code(err), ShouldEqual, codes.FailedPrecondition)
			So(res, ShouldBeNil)
			So(sleeps, ShouldEqual, 0)
		})
	})
}

func TestWaitAll(t *testing.T) {
	t.Parallel()

	Convey("With context", t, func() {
		completionTimes := map[string]time.Duration{
			"0":     0,
			"1":     time.Hour,
			"2":     2 * time.Hour,
			"error": 2 * time.Hour,
			"slow":  5 * time.Hour,
		}

		// Advance mock time based on the longest living timer.
		contextTimeout := 10 * time.Hour
		ctx := mockContext("wait-slow", nil, &contextTimeout)

		client := swarmingtest.Client{
			TaskResultMock: func(ctx context.Context, taskID string, perf bool) (*swarmingv2.TaskResultResponse, error) {
				state := swarmingv2.TaskState_PENDING
				if clock.Since(ctx, testclock.TestRecentTimeUTC) > completionTimes[taskID] {
					if taskID == "error" {
						return nil, status.Errorf(codes.PermissionDenied, "boo")
					}
					state = swarmingv2.TaskState_COMPLETED
				}
				return &swarmingv2.TaskResultResponse{
					TaskId: taskID,
					State:  state,
				}, nil
			},
		}

		call := func(taskIDs []string) (stringset.Set, error) {
			var out []*swarmingv2.TaskResultResponse
			var m sync.Mutex
			err := WaitAll(ctx, &client, taskIDs, false, func(resp *swarmingv2.TaskResultResponse) {
				m.Lock()
				out = append(out, resp)
				m.Unlock()
			})
			visited := stringset.New(3)
			for _, resp := range out {
				visited.Add(resp.TaskId)
			}
			So(len(visited), ShouldEqual, len(out)) // no dups
			return visited, err
		}

		Convey("Success", func() {
			visited, err := call([]string{"0", "1", "2", "slow"})
			So(err, ShouldBeNil)
			So(visited.ToSortedSlice(), ShouldResemble, []string{"0", "1", "2", "slow"})
		})

		Convey("Timeout", func() {
			contextTimeout = time.Hour + 30*time.Minute
			visited, err := call([]string{"0", "1", "2", "slow"})
			So(err, ShouldEqual, context.Canceled)
			// Note: due to race conditions in terminating concurrent goroutines, we
			// can't reliably assert that both "0" and "1" have been visited. But "2"
			// should **not** have been visited for sure.
			So(visited.Has("2"), ShouldBeFalse)
		})

		Convey("RPC error", func() {
			_, err := call([]string{"error", "0", "1", "slow"})
			So(status.Code(err), ShouldEqual, codes.PermissionDenied)
		})
	})
}

func TestWaitAny(t *testing.T) {
	t.Parallel()

	Convey("With context", t, func() {
		completionTimes := map[string]time.Duration{
			"1":     time.Hour,
			"2":     2 * time.Hour,
			"error": 2 * time.Hour,
			"slow":  5 * time.Hour,
		}

		// Advance mock time based on the longest living timer.
		contextTimeout := 10 * time.Hour
		ctx := mockContext("wait-slow", nil, &contextTimeout)

		client := swarmingtest.Client{
			TaskResultMock: func(ctx context.Context, taskID string, perf bool) (*swarmingv2.TaskResultResponse, error) {
				state := swarmingv2.TaskState_PENDING
				if clock.Since(ctx, testclock.TestRecentTimeUTC) > completionTimes[taskID] {
					if taskID == "error" {
						return nil, status.Errorf(codes.PermissionDenied, "boo")
					}
					state = swarmingv2.TaskState_COMPLETED
				}
				return &swarmingv2.TaskResultResponse{
					TaskId: taskID,
					State:  state,
				}, nil
			},
		}

		Convey("Success", func() {
			res, err := WaitAny(ctx, &client, []string{"slow", "1", "2"}, false)
			So(err, ShouldBeNil)
			// TODO(vadimsh): Theoretically "2" can win the race too, but looks like
			// it isn't happening.
			So(res.TaskId, ShouldEqual, "1")
		})

		Convey("Timeout", func() {
			contextTimeout = 30 * time.Minute
			res, err := WaitAny(ctx, &client, []string{"slow", "1", "2"}, false)
			So(err, ShouldEqual, context.Canceled)
			So(res, ShouldBeNil)
		})

		Convey("RPC error", func() {
			res, err := WaitAny(ctx, &client, []string{"slow", "error"}, false)
			So(status.Code(err), ShouldEqual, codes.PermissionDenied)
			So(res, ShouldBeNil)
		})
	})
}

func mockContext(drivingTimer string, sleeps *int, timeout *time.Duration) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	ctx = mathrand.Set(ctx, rand.New(rand.NewSource(0)))

	ctx, clk := testclock.UseTime(ctx, testclock.TestRecentTimeUTC)
	clk.SetTimerCallback(func(d time.Duration, t clock.Timer) {
		// Advance clock only based on a single running timer. The rest will
		// follow. Advancing clock on ticks of all timers makes no sense, since
		// these timers are running in parallel.
		if drivingTimer == "" || testclock.HasTags(t, drivingTimer) {
			if clk.Now().Sub(testclock.TestRecentTimeUTC) > *timeout {
				cancel()
			} else {
				if sleeps != nil {
					*sleeps += 1
				}
				clk.Add(d)
			}
		}
	})

	return ctx
}
