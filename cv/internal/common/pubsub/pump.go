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
	"sync/atomic"
	"time"

	"cloud.google.com/go/pubsub"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/dispatcher"
	"go.chromium.org/luci/common/sync/dispatcher/buffer"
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
	// The messages are not yet acknowledged when they are passed to this
	// function, but will be right after.
	// If the function returns a transient error, all the messages in the batch
	// will be negatively acknowledged so that they are retried.
	ProcessBatch ProcessBatchFunc

	// ProjectID is the project id for the subscription below.
	ProjectID string

	// SubID is the id of the pubsub subscription to pull messages from.
	// It must exist.
	SubID string

	// Options are optional. Only nonzero fields will be applied.
	Options Options

	// onReceive is intended for testing only.
	onReceive func()
}

// Options allow customizing the operation of a MessagePump
type Options struct {
	// BatchingPeriod defines how long the pump will wait for a batch to fill up
	// before processing it. (Unless a batch reaches MaxBatchSize, see below.)
	BatchingPeriod time.Duration

	// ProcessDuration defines the duration of the Process() execution.
	// Combined with the frequency of the cron job, determines the number of
	// concurrent pollers hitting the pubsub subscription.
	ProcessDuration time.Duration

	// MaxBatchSize is how many messages to process at once.
	MaxBatchSize int

	// MaxOutstandingMessages controls how many pubsub messages can be leased
	// at any given time by the client.
	MaxOutstandingMessages int
}

// ProcessBatchFunc is the signature that the batch processing function needs
// to have.
type ProcessBatchFunc func(context.Context, []*pubsub.Message) error

func defaultOptions() Options {
	return Options{
		BatchingPeriod:  500 * time.Millisecond,
		ProcessDuration: 5 * time.Minute,
		MaxBatchSize:    20,
		// Since this is intended to be a distributed poller, do not pull too many
		// messages off of pubsub to avoid starving concurrent pollers.
		// Not too many: Five batches worth. Chosen by fair dice roll.
		MaxOutstandingMessages: 100,
	}
}

// batchStatus is to communicate to Process() about transient/non-transient errors
// in a processed batch.
type batchStatus int

const (
	ok    batchStatus = iota // No errors occurred in the batch.
	trans                    // Transient errors occurred in the batch, retry the whole batch.
	perm                     // Permanent errors occurred in the batch, drop the whole batch.
)

// Process is the endpoint that (e.g. by cron job) needs to periodically hit to
// operate the PullingBatchProcessor.
//
// It creates the pubsub client and processes notifications for up to
// Options.CronRunTime.
func (pbp *PullingBatchProcessor) Process(ctx context.Context) error {
	// These are atomically incremented when batch processing results in either
	// kind of error.
	//
	// Process() will return an error if there's one or more permanent errors.
	var permanentErrorCount, transientErrorCount int32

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
	sub.ReceiveSettings.MaxOutstandingMessages = pbp.Options.MaxOutstandingMessages
	sub.ReceiveSettings.NumGoroutines = 1

	// Get the first permanent error for surfacing details.
	firstPermErr := make(chan error, 1)

	dc, err := dispatcher.NewChannel(ctx, &dispatcher.Options{
		Buffer: buffer.Options{
			BatchItemsMax: pbp.Options.MaxBatchSize,
			BatchAgeMax:   pbp.Options.BatchingPeriod,
		},
	}, func(data *buffer.Batch) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		switch status, err := pbp.onBatch(ctx, data); status {
		case perm:
			atomic.AddInt32(&permanentErrorCount, 1)
			select {
			case firstPermErr <- err:
			default:
			}
		case trans:
			atomic.AddInt32(&transientErrorCount, 1)
		}
		return nil
	})
	if err != nil {
		// Only expected if cannot allocate a buffer.
		panic(err)
	}
	cctx, cancel := clock.WithTimeout(ctx, pbp.Options.ProcessDuration)
	defer cancel()
	err = sub.Receive(cctx, func(ctx context.Context, msg *pubsub.Message) {
		dc.C <- msg
		if pbp.onReceive != nil {
			pbp.onReceive()
		}
	})
	dc.CloseAndDrain(ctx)
	if err != nil {
		return errors.Annotate(err, "failed call to pubsub receive").Err()
	}

	logging.Debugf(ctx, "Processed %d batches with transient errors, %d with permanent errors", transientErrorCount, permanentErrorCount)

	if permanentErrorCount > 0 {
		select {
		case firstErr := <-firstPermErr:
			return errors.Reason("Process had non-transient errors. E.g. %q. Review logs for more details.", firstErr).Err()
		default:
			logging.Errorf(ctx, "Unable to get first permanent error in the batch")
			return errors.New("Process had non-transient errors. Review logs for details.")
		}
	}
	return nil
}

func normalizeOptions(opts *Options) {
	defaults := defaultOptions()
	if opts.BatchingPeriod == 0 {
		opts.BatchingPeriod = defaults.BatchingPeriod
	}
	if opts.ProcessDuration == 0 {
		opts.ProcessDuration = defaults.ProcessDuration
	}
	if opts.MaxBatchSize == 0 {
		opts.MaxBatchSize = defaults.MaxBatchSize
	}
	if opts.MaxOutstandingMessages == 0 {
		opts.MaxOutstandingMessages = defaults.MaxOutstandingMessages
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
	normalizeOptions(&pbp.Options)
	return nil
}

func (pbp *PullingBatchProcessor) onBatch(ctx context.Context, batch *buffer.Batch) (batchStatus, error) {
	msgs := make([]*pubsub.Message, len(batch.Data))
	for i := range batch.Data {
		msgs[i] = batch.Data[i].Item.(*pubsub.Message)
	}

	// Do not rely on msgs after passing them to ProcessBatch, as it could have
	// changed them; instead use the batch itself to ack or nack the messages.
	//
	// Also note that ProcessBatch is allowed to ack/nack messages itself,
	// for those messages, our acking/nacking below will have no effect.
	err := pbp.ProcessBatch(ctx, msgs)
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

func ackAll(batch *buffer.Batch) {
	for _, bi := range batch.Data {
		bi.Item.(*pubsub.Message).Ack()
	}
}

func nackAll(batch *buffer.Batch) {
	for _, bi := range batch.Data {
		bi.Item.(*pubsub.Message).Nack()
	}
}
