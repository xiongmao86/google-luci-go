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
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/rand/mathrand"
	swarmingv2 "go.chromium.org/luci/swarming/proto/api_v2"
)

// WaitOne waits for a task to finish (successfully or not).
//
// On success returns task's final status and a nil error.
//
// Exits early if the context expires or if Swarming replies with a fatal RPC
// error. Returns a non-nil error in this case. It will either be a gRPC error
// or a context error.
func WaitOne(ctx context.Context, client Client, taskID string, withPerf bool) (*swarmingv2.TaskResultResponse, error) {
	startedTime := clock.Now(ctx)
	for {
		res, err := client.TaskResult(ctx, taskID, withPerf)
		switch status.Code(err) {
		case codes.OK:
			// Exit if the task is done.
			if res.State != swarmingv2.TaskState_PENDING && res.State != swarmingv2.TaskState_RUNNING {
				// Check this API invariant, since the caller likely relies on TaskId in
				// the response to match it to the original request.
				if res.TaskId != taskID {
					return nil, status.Errorf(codes.FailedPrecondition, "expecting TaskResultResponse with task ID %q, but got %q", taskID, res.TaskId)
				}
				return res, nil
			}
		case codes.Internal, codes.Unknown, codes.Unavailable:
			// Definitely a transient error, try again later. Note that gRPC client
			// likely implements its own retry loop already, but we don't want to
			// rely on its configuration: WaitOne promises to retry transient errors
			// "forever" (until the context expires).
		case codes.DeadlineExceeded, codes.Canceled:
			// This can be a server side or a client side error. If it is a client
			// side error (e.g. our context has expired), we'll discover it soon
			// enough when we try to sleep. If it is a server side error, we'll retry.
		default:
			// A fatal RPC error.
			return nil, err
		}

		// Start with a 1 second delay and for each 30 seconds of waiting add
		// another second until hitting the ceiling.
		delay := time.Second + clock.Since(ctx, startedTime)/30
		if delay >= 15*time.Second {
			delay = 15 * time.Second
		}

		// Randomize delay to avoid visiting all pending tasks in a lockstep when
		// called by WaitAll or WaitAny.
		delay += time.Duration(mathrand.Int63n(ctx, int64(delay/3)))

		// Sleep, but be ready for the context to expire while we sleep.
		clock.Sleep(clock.Tag(ctx, "wait-"+taskID), delay)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
}

// WaitAll blocks until all of the given tasks finish (successfully or not).
//
// Calls the given callback as soon as any of given tasks finishes. The callback
// will be called concurrently if multiple tasks finish at once. The callback
// should not block. If it needs to do further processing, it should do it
// asynchronously.
//
// Exits with no error if all tasks finish.
//
// Exits early if the context expires or if Swarming replies with a fatal RPC
// error on any of sent RPCs. As soon as this happens all pending waits are
// canceled. Returns a non-nil error in this case. It will either be a gRPC
// error or a context error.
func WaitAll(ctx context.Context, client Client, taskIDs []string, withPerf bool, sink func(*swarmingv2.TaskResultResponse)) error {
	eg, gctx := errgroup.WithContext(ctx)

	var reported int32
	for _, taskID := range taskIDs {
		taskID := taskID
		eg.Go(func() error {
			res, err := WaitOne(gctx, client, taskID, withPerf)
			if err == nil && gctx.Err() == nil {
				sink(res)
				atomic.AddInt32(&reported, 1)
			}
			return err
		})
	}

	if err := eg.Wait(); err != nil {
		// If reported all tasks, then ignore any errors here. They can
		// theoretically happen due to context cancellation racing with the
		// successful completion. This should be super rare, but the check isn't
		// difficult either.
		if atomic.LoadInt32(&reported) == int32(len(taskIDs)) {
			return nil
		}
		// Return a cleaner error if the root context expires (instead of
		// "aborted RPC call" error).
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}

	return nil
}

// WaitAny blocks until any of the given tasks finishes (successfully or not).
//
// On success (if some of the given tasks finishes), returns task's final
// status and a nil error. If multiple tasks finish at the same timer, returns
// any one of them.
//
// Exits early if the context expires or if Swarming replies with a fatal error
// on any of sent RPCs. As soon as this happens all pending waits are canceled.
// Returns nil result and non-nil error in this case. It will either be a gRPC
// error or a context error.
func WaitAny(ctx context.Context, client Client, taskIDs []string, withPerf bool) (*swarmingv2.TaskResultResponse, error) {
	ctx, done := context.WithCancel(ctx)
	defer done()

	var success *swarmingv2.TaskResultResponse
	err := WaitAll(ctx, client, taskIDs, withPerf, func(res *swarmingv2.TaskResultResponse) {
		success = res
		done() // got one result, abort waiting for the rest
	})

	// If got a result, ignore any potential error (which most likely be
	// "context was canceled", since we canceled the context ourselves).
	if success != nil {
		return success, nil
	}

	return nil, err
}
