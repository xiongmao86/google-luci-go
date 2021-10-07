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

package impl

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq/tqtesting"

	"go.chromium.org/luci/cv/internal/common/eventbox"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/run/eventpb"
	"go.chromium.org/luci/cv/internal/run/impl/longops"
	"go.chromium.org/luci/cv/internal/run/impl/state"
	"go.chromium.org/luci/cv/internal/run/runtest"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/common/retry/transient"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestLongOps(t *testing.T) {
	t.Parallel()

	Convey("Manager handles long ops", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()
		const runID = "chromium/222-1-deadbeef"
		const initialEVersion = 10
		So(datastore.Put(ctx, &run.Run{
			ID:       runID,
			Status:   run.Status_RUNNING,
			EVersion: initialEVersion,
		}), ShouldBeNil)

		loadRun := func(ctx context.Context) *run.Run {
			ret := &run.Run{ID: runID}
			So(datastore.Get(ctx, ret), ShouldBeNil)
			return ret
		}

		notifier := run.NewNotifier(ct.TQDispatcher)
		proc := &runProcessor{
			runID:        runID,
			runNotifier:  notifier,
			tqDispatcher: ct.TQDispatcher,
		}

		// Create a new request.
		rs := &state.RunState{Run: *loadRun(ctx)}
		opID := rs.EnqueueLongOp(&run.OngoingLongOps_Op{
			Deadline: timestamppb.New(ct.Clock.Now().Add(time.Minute)),
			Work: &run.OngoingLongOps_Op_PostStartMessage{
				PostStartMessage: true,
			},
		})
		So(rs.OngoingLongOps.GetOps(), ShouldHaveLength, 1)

		// Simulate what happens when Run state is transactionally updated.
		So(datastore.RunInTransaction(ctx, func(ctx context.Context) error {
			return proc.SaveState(ctx, eventbox.State(rs), eventbox.EVersion(rs.EVersion+1))
		}, nil), ShouldBeNil)

		// Verify that Run's state records new Long operation.
		r := loadRun(ctx)
		So(r.OngoingLongOps.GetOps(), ShouldHaveLength, 1)
		op := r.OngoingLongOps.GetOps()[opID]
		So(op, ShouldResembleProto, &run.OngoingLongOps_Op{
			CancelRequested: false,
			Deadline:        timestamppb.New(ct.Clock.Now().Add(time.Minute)),
			Work: &run.OngoingLongOps_Op_PostStartMessage{
				PostStartMessage: true,
			},
		})
		// Verify that long op task was enqueued.
		So(ct.TQ.Tasks().Payloads(), ShouldResembleProto, []proto.Message{
			&eventpb.DoLongOpTask{
				OperationId: opID,
				RunId:       runID,
			},
		})

		Convey("manager handles Long Operation TQ task", func() {
			manager := New(notifier, nil, nil, nil, nil, nil, nil)

			Convey("OK", func() {
				called := false
				manager.testDoLongOperationWithDeadline = func(ctx context.Context, _ *longops.Base) (*eventpb.LongOpCompleted, error) {
					called = true
					d, ok := ctx.Deadline()
					So(ok, ShouldBeTrue)
					So(d.UTC(), ShouldResemble, op.GetDeadline().AsTime())
					return &eventpb.LongOpCompleted{}, nil
				}
				ct.TQ.Run(ctx, tqtesting.StopAfterTask(eventpb.DoLongOpTaskClass))
				So(called, ShouldBeTrue)
				runtest.AssertReceivedLongOpCompleted(ctx, runID, &eventpb.LongOpCompleted{OperationId: opID})
			})

			Convey("CancelRequested handling", func() {
				rs := &state.RunState{Run: *loadRun(ctx)}
				rs.RequestLongOpCancellation(opID)
				rs.EVersion++
				So(datastore.Put(ctx, &rs.Run), ShouldBeNil)

				called := false
				manager.testDoLongOperationWithDeadline = func(ctx context.Context, opBase *longops.Base) (*eventpb.LongOpCompleted, error) {
					called = true
					So(opBase.IsCancelRequested(), ShouldBeTrue)
					return &eventpb.LongOpCompleted{Cancelled: true}, nil
				}
				ct.TQ.Run(ctx, tqtesting.StopAfterTask(eventpb.DoLongOpTaskClass))
				So(called, ShouldBeTrue)
				runtest.AssertReceivedLongOpCompleted(ctx, runID, &eventpb.LongOpCompleted{OperationId: opID, Cancelled: true})
			})

			Convey("Expired long op must not be executed, but Run Manager should be notified", func() {
				ct.Clock.Add(time.Hour)
				called := false
				manager.testDoLongOperationWithDeadline = func(ctx context.Context, _ *longops.Base) (*eventpb.LongOpCompleted, error) {
					called = true
					return &eventpb.LongOpCompleted{}, nil
				}
				ct.TQ.Run(ctx, tqtesting.StopAfterTask(eventpb.DoLongOpTaskClass))
				So(called, ShouldBeFalse)
				runtest.AssertReceivedLongOpCompleted(ctx, runID, &eventpb.LongOpCompleted{OperationId: opID})
			})

			Convey("Transient failure is retried", func() {
				called := 0
				manager.testDoLongOperationWithDeadline = func(ctx context.Context, _ *longops.Base) (*eventpb.LongOpCompleted, error) {
					called++
					if called == 1 {
						return nil, errors.New("troops", transient.Tag)
					}
					return &eventpb.LongOpCompleted{}, nil
				}
				ct.TQ.Run(ctx, tqtesting.StopAfterTask(eventpb.DoLongOpTaskClass))
				So(called, ShouldEqual, 2)
				runtest.AssertReceivedLongOpCompleted(ctx, runID, &eventpb.LongOpCompleted{OperationId: opID})
			})

			Convey("Non-transient failure is fatal", func() {
				called := 0
				manager.testDoLongOperationWithDeadline = func(ctx context.Context, _ *longops.Base) (*eventpb.LongOpCompleted, error) {
					called++
					if called == 1 {
						return nil, errors.New("foops")
					}
					return &eventpb.LongOpCompleted{}, nil
				}
				ct.TQ.Run(ctx, tqtesting.StopAfterTask(eventpb.DoLongOpTaskClass))
				So(called, ShouldEqual, 1)
				runtest.AssertReceivedLongOpCompleted(ctx, runID, &eventpb.LongOpCompleted{OperationId: opID})
			})

			Convey("Doesn't execute in weird cases", func() {
				Convey("Run deleted", func() {
					So(datastore.Delete(ctx, &run.Run{ID: runID}), ShouldBeNil)
					called := false
					manager.testDoLongOperationWithDeadline = func(ctx context.Context, _ *longops.Base) (*eventpb.LongOpCompleted, error) {
						called = true
						return &eventpb.LongOpCompleted{}, nil
					}
					ct.TQ.Run(ctx, tqtesting.StopAfterTask(eventpb.DoLongOpTaskClass))
					So(called, ShouldBeFalse)
					runtest.AssertEventboxEmpty(ctx, runID)
				})
				Convey("Long op is no longer known", func() {
					r := loadRun(ctx)
					r.OngoingLongOps = nil
					So(datastore.Put(ctx, r), ShouldBeNil)
					called := false
					manager.testDoLongOperationWithDeadline = func(ctx context.Context, _ *longops.Base) (*eventpb.LongOpCompleted, error) {
						called = true
						return &eventpb.LongOpCompleted{}, nil
					}
					ct.TQ.Run(ctx, tqtesting.StopAfterTask(eventpb.DoLongOpTaskClass))
					So(called, ShouldBeFalse)
					runtest.AssertEventboxEmpty(ctx, runID)
				})
			})
		})
	})
}

func TestLongOpCancellationChecker(t *testing.T) {
	t.Parallel()

	Convey("longOpCancellationChecker works", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()
		const runID = "chromium/222-1-deadbeef"
		const opID = "op-1"

		So(datastore.Put(ctx, &run.Run{
			ID:       runID,
			Status:   run.Status_RUNNING,
			EVersion: 1,
			OngoingLongOps: &run.OngoingLongOps{
				Ops: map[string]*run.OngoingLongOps_Op{
					opID: {
						CancelRequested: false, // changed in tests below
						// Other fields aren't relevant to this test.
					},
				},
			},
		}), ShouldBeNil)

		loadRun := func() *run.Run {
			ret := &run.Run{ID: runID}
			So(datastore.Get(ctx, ret), ShouldBeNil)
			return ret
		}

		done := make(chan struct{})

		assertDone := func() {
			select {
			case <-done:
			case <-ctx.Done():
				So("context expired before background goroutine was done", ShouldBeFalse)
			}
		}
		assertNotDone := func() {
			select {
			case <-done:
				So("background goroutine is done", ShouldBeFalse)
			default:
			}
		}

		Convey("No cancellation", func() {
			isCancelRequested := longOpCancellationChecker(ctx, loadRun(), opID, time.Second, done)
			So(isCancelRequested(), ShouldBeFalse)
			ct.Clock.Add(time.Minute)
			So(isCancelRequested(), ShouldBeFalse)
			assertNotDone()
		})

		Convey("Background goroutine lifetime is bounded by context", func() {
			Convey("context expires", func() {
				innerCtx, ctxCancel := clock.WithTimeout(ctx, time.Minute)
				defer ctxCancel() // to cleanup test resources, not actually relevant to the test
				isCancelRequested := longOpCancellationChecker(innerCtx, loadRun(), opID, time.Second, done)
				ct.Clock.Add(time.Hour) // expire the context
				assertDone()
				// But isCancelRequested must continue returning false.
				So(isCancelRequested(), ShouldBeFalse)
			})

			Convey("context is cancelled", func() {
				innerCtx, ctxCancel := clock.WithTimeout(ctx, time.Minute)
				isCancelRequested := longOpCancellationChecker(innerCtx, loadRun(), opID, time.Second, done)
				ctxCancel()
				assertDone()
				// But isCancelRequested must continue returning false.
				So(isCancelRequested(), ShouldBeFalse)
			})
		})

		Convey("Initial Run state with cancellation request is noticed immediately", func() {
			r := loadRun()
			r.OngoingLongOps.GetOps()[opID].CancelRequested = true
			So(datastore.Put(ctx, r), ShouldBeNil)

			isCancelRequested := longOpCancellationChecker(ctx, loadRun(), opID, time.Second, done)
			So(isCancelRequested(), ShouldBeTrue)
			// Background goroutine shouldn't even be started, hence the `done`
			// channel should remain open.
			assertNotDone()
		})

		Convey("Notices cancellation request eventually", func() {
			isCancelRequested := longOpCancellationChecker(ctx, loadRun(), opID, time.Second, done)
			So(isCancelRequested(), ShouldBeFalse)

			r := loadRun()
			r.OngoingLongOps.GetOps()[opID].CancelRequested = true
			So(datastore.Put(ctx, r), ShouldBeNil)
			ct.Clock.Add(time.Minute)

			// Must be done soon.
			assertDone()
			// Now, the cancelation request must be noticed.
			So(isCancelRequested(), ShouldBeTrue)
		})

		Convey("Robust in case of weird cases which should not happen in practice", func() {
			Convey("Notices Run losing track of this long operation", func() {
				isCancelRequested := longOpCancellationChecker(ctx, loadRun(), opID, time.Second, done)
				So(isCancelRequested(), ShouldBeFalse)

				r := loadRun()
				r.OngoingLongOps = nil
				So(datastore.Put(ctx, r), ShouldBeNil)
				ct.Clock.Add(time.Minute)

				// Must be done soon.
				assertDone()
				So(isCancelRequested(), ShouldBeTrue)
			})

			Convey("Notices Run deletion", func() {
				isCancelRequested := longOpCancellationChecker(ctx, loadRun(), opID, time.Second, done)
				So(isCancelRequested(), ShouldBeFalse)

				So(datastore.Delete(ctx, loadRun()), ShouldBeNil)
				ct.Clock.Add(time.Minute)

				// Must be done soon.
				assertDone()
				So(isCancelRequested(), ShouldBeTrue)
			})
		})
	})
}
