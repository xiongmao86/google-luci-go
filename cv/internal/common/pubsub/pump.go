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

// Package pubsub provides a generic way to batch pubsub pull
// notifications.
package pubsub

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"cloud.google.com/go/pubsub"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/cv/internal/common"
)

// PullingBatchProcessor batches notifications pulled from a pubsub
// subscription, and calls a custom process function on each batch.
//
// Provides an endpoint to be called by e.g. a cron job that starts the message
// pulling and processing cycle for the specified time. (See .Process())
type PullingBatchProcessor struct {
	// ProcessBatch is a function to handle one batch of messages.
	//
	// The messages aren't yet ack-ed when they are passed to this func.
	// The func is allowed to Ack or Nack them as it sees fit.
	// This can be useful, for example, if processing some messages in a batch
	// succeeds and fails on others.
	//
	// As a fail-safe, PullingBatchProcessor will **always** call Nack() or
	// Ack() on all the messages after ProcessBatch completes.
	// This is fine because PubSub client ignores any subsequent calls to Nack
	// or Ack, thus the fail-safe won't override any Nack/Ack previously issued
	// by the ProcessBatch.
	//
	// The fail-safe uses Nack() if the error returned by the ProcessBatch is
	// transient, thus asking for re-delivery and an eventual retry.
	// Ack() is used otherwise, which prevents retries on permanent errors.
	ProcessBatch ProcessBatchFunc

	// ProjectID is the project id for the subscription below.
	ProjectID string

	// SubID is the id of the pubsub subscription to pull messages from.
	// It must exist.
	SubID string

	// Options are optional. Only nonzero fields will be applied.
	Options Options

	testOnReceive func()
}

// Options allow customizing the operation of a MessagePump
type Options struct {
	// ProcessDuration defines the duration of the Process() execution.
	// Combined with the frequency of the cron job, it determines the number of
	// concurrent pollers hitting the pubsub subscription.
	ProcessDuration time.Duration

	// MaxBatchSize limits how many messages to process at once.
	MaxBatchSize int
}

// ProcessBatchFunc is the signature that the batch processing function needs
// to have.
type ProcessBatchFunc func(context.Context, []*pubsub.Message) error

func defaultOptions() Options {
	return Options{
		ProcessDuration: 5 * time.Minute,
		MaxBatchSize:    20,
	}
}

// batchErrKind is to communicate to Process() about transient/non-transient errors
// in a processed batch.
type batchErrKind int

const (
	ok    batchErrKind = iota // No errors occurred in the batch.
	trans                     // Transient errors occurred in the batch, retry the whole batch.
	perm                      // Permanent errors occurred in the batch, drop the whole batch.
)

// concurrentSenders limits how many batches we can send concurrently.
const concurrentSenders = 5

// Process is the endpoint that (e.g. by cron job) should be periodically hit
// to operate the PullingBatchProcessor.
//
// It creates the pubsub client and processes notifications for up to
// Options.CronRunTime.
func (pbp *PullingBatchProcessor) Process(ctx context.Context) error {
	client, err := pubsub.NewClient(ctx, pbp.ProjectID)
	if err != nil {
		return err
	}
	defer func() {
		if err := client.Close(); err != nil {
			logging.Errorf(ctx, "failed to close PubSub client: %s", err)
		}
	}()

	sub := client.Subscription(pbp.SubID)
	sub.ReceiveSettings.Synchronous = true
	sub.ReceiveSettings.NumGoroutines = 1
	// Only lease as many messages from pubsub as we can concurrently send.
	sub.ReceiveSettings.MaxOutstandingMessages = pbp.Options.MaxBatchSize * concurrentSenders

	// Receive pubsub messages, placing them into a channel.
	ch := make(chan *pubsub.Message)
	var receiveErr error
	go func() {
		defer close(ch)
		receiveCtx, receiveCancel := clock.WithTimeout(ctx, pbp.Options.ProcessDuration)
		defer receiveCancel()
		logging.Debugf(ctx, "PullingBatchProcessor: starting receiving PubSub messages")
		receiveErr = sub.Receive(receiveCtx, func(ctx context.Context, msg *pubsub.Message) {
			logging.Debugf(ctx, "onReceive %q start", msg.Data)
			ch <- msg
			logging.Debugf(ctx, "onReceive %q   end", msg.Data)
			if pbp.testOnReceive != nil {
				pbp.testOnReceive()
			}
		})
		logging.Debugf(ctx, "PullingBatchProcessor: stopped receiving PubSub messages")
	}()

	// Process the messages in at most concurrentSenders goroutines,
	// batching as possible.
	var permanentErrorCount, transientErrorCount int32
	var firstPermErr error
	var wg sync.WaitGroup
	wg.Add(concurrentSenders)
	for sender := 0; sender < concurrentSenders; sender++ {
		go func() {
			defer wg.Done()
			for {
				batch := nextBatch(ch, pbp.Options.MaxBatchSize)
				if len(batch) == 0 {
					return // channel is closed, all done.
				}
				switch status, err := pbp.onBatch(ctx, batch); status {
				case perm:
					if atomic.AddInt32(&permanentErrorCount, 1) == 1 {
						firstPermErr = err
					}
				case trans:
					atomic.AddInt32(&transientErrorCount, 1)
				}
			}
		}()
	}
	wg.Wait()

	if receiveErr != nil {
		// Receive exitted due to something other than timeout or cancellation, i.e. non-retryable service error.
		return errors.Annotate(receiveErr, "failed call to pubsub receive").Err()
	}

	logging.Debugf(ctx, "PullingBatchProcessor: error stats: %d batches with transient and %d with permanent errors", transientErrorCount, permanentErrorCount)
	if permanentErrorCount > 0 {
		return errors.Reason("Process had non-transient errors. E.g. %q. Review logs for more details.", firstPermErr).Err()
	}
	return nil
}

func (opts *Options) normalize() {
	defaults := defaultOptions()
	if opts.ProcessDuration == 0 {
		opts.ProcessDuration = defaults.ProcessDuration
	}
	if opts.MaxBatchSize == 0 {
		opts.MaxBatchSize = defaults.MaxBatchSize
	}
}

// Validate checks missing required fields and normalizes options.
func (pbp *PullingBatchProcessor) Validate() error {
	if pbp.ProjectID == "" {
		return errors.Reason("MessagePump.ProjectID is required").Err()
	}
	if pbp.SubID == "" {
		return errors.Reason("MessagePump.SubID is required").Err()
	}
	if pbp.ProcessBatch == nil {
		return errors.Reason("MessagePump.ProcessBatch is required").Err()
	}
	pbp.Options.normalize()
	return nil
}

func (pbp *PullingBatchProcessor) onBatch(ctx context.Context, batch []*pubsub.Message) (batchErrKind, error) {
	logging.Debugf(ctx, "PullingBatchProcessor: onBatch [%d]", len(batch))

	// Do not rely on msgs after passing them to ProcessBatch, as it could have
	// changed them; instead use the batch itself to ack or nack the messages.
	//
	// Also note that ProcessBatch is allowed to ack/nack messages itself,
	// for those messages, our acking/nacking below will have no effect.
	err := pbp.ProcessBatch(ctx, batch)
	switch {
	case transient.Tag.In(err):
		// Ask for re-delivery later.
		common.LogError(ctx, errors.Annotate(err, "NACKing for redelivery").Err())
		nackAll(batch)
		return trans, err
	case err != nil:
		common.LogError(ctx, errors.Annotate(err, "ACKing to avoid retries").Err())
		ackAll(batch)
		return perm, err
	default:
		ackAll(batch)
		return ok, err
	}
}

func ackAll(batch []*pubsub.Message) {
	for _, msg := range batch {
		msg.Ack()
	}
}

func nackAll(batch []*pubsub.Message) {
	for _, msg := range batch {
		msg.Nack()
	}
}

// nextBatch takes at least 1 item from the channel and at most maxSize.
//
// Waits for either 1 item to be available or channel to be closed.
// If channel has >= 1 item, doesn't block on fetching maxSize.
//
// If returned batch has size of 0, it means that channel is closed.
func nextBatch(ch chan *pubsub.Message, maxSize int) []*pubsub.Message {
	msg, stillOpen := <-ch
	if !stillOpen {
		return nil
	}
	out := make([]*pubsub.Message, 1, maxSize)
	out[0] = msg
	for len(out) < maxSize {
		select {
		case msg, stillOpen = <-ch:
			if !stillOpen {
				return out
			}
			out = append(out, msg)
		default:
			// No more items
			return out
		}
	}
	return out
}
