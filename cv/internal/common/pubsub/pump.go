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
)

// PullingBatchProcessor batches notifications pulled from a pubsub
// subscription, and calls a custom process function on each batch.
//
// It wraps a dispatcher.Channel and provides an endpoint to be called by e.g.
// a cron job that starts the message pulling and processing cycle for the
// specified time. (See .Cron())
// It can also run arbitrary functions at the start and end of the execution of
// this cycle. (See .PreCron and .PostCron)
type PullingBatchProcessor struct {

	// ProcessBatch is a function to handle one batch of messages.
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
	Options *Options

	// PreCron is run at the beginning of each execution of Cron.
	//
	// The context it returns (or one derived from it) will be passed to
	// ProcessBatch, so this can be used to init context-bound things that the
	// latter needs to use accross calls, and cannot be put elsewhere.
	//
	// If this returns an error, the whole .Cron() run will be aborted but
	// PostCron (if non-nil) will still be run.
	PreCron func(ctx context.Context) (context.Context, error)

	// PostCron is guaranteed to run at the end of the execution of Cron.
	//
	// It gets the context returned by PreCron (or one derived from it), so it
	// could be used to clean up after it.
	PostCron func(ctx context.Context)
}

// Options allow customizing the operation of a MessagePump
type Options struct {
	// BatchingPeriod defines how long the pump will wait for a batch to fill up
	// before processing it.
	BatchingPeriod time.Duration

	// CronRunTime defines the duration of the Cron() execution.
	// Combined with the frequency of the cron job, determines the number of
	// concurrent pollers hitting the pubsub subscription.
	CronRunTime time.Duration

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
		BatchingPeriod: 500 * time.Millisecond,
		CronRunTime:    10 * time.Minute,
		MaxBatchSize:   20,
		// Since this is intended to be a distributed poller, do not pull too many
		// messages off of pubsub to avoid starving concurrent pollers.
		// Not too many: Five batches worth. Chosen by fair dice roll.
		MaxOutstandingMessages: 100,
	}
}

// Cron is the endpoint that the cron job needs to periodically hit to operate
// the PullingBatchProcessor.
//
// It creates the pubsub client and processes notifications for up to
// Options.CronRunTime.
func (pbp *PullingBatchProcessor) Cron(ctx context.Context) error {
	// hadPermanentErrors is atomically incremented on when the processing of a
	// batch results in a non-transient error.
	//
	// This being non-zero will make Cron() return an error stating this.
	var hadPermanentErrors int32
	ctx, cancel := clock.WithTimeout(ctx, pbp.Options.CronRunTime)
	defer cancel()

	var err error
	if pbp.PreCron != nil {
		ctx, err = pbp.PreCron(ctx)
	}
	if pbp.PostCron != nil {
		defer pbp.PostCron(ctx)
	}
	if err != nil {
		return err
	}

	client, err := pubsub.NewClient(ctx, pbp.ProjectID)
	if err != nil {
		return err
	}
	defer func() {
		if err := client.Close(); err != nil {
			logging.Errorf(ctx, "while closing pubsub client: %s", err)
		}
	}()

	sub := client.Subscription(pbp.SubID)
	sub.ReceiveSettings.Synchronous = true
	sub.ReceiveSettings.MaxOutstandingMessages = pbp.Options.MaxOutstandingMessages
	sub.ReceiveSettings.NumGoroutines = 1

	dc, err := dispatcher.NewChannel(ctx, &dispatcher.Options{
		Buffer: buffer.Options{
			BatchItemsMax: pbp.Options.MaxBatchSize,
			BatchAgeMax:   pbp.Options.BatchingPeriod,
		},
	}, func(data *buffer.Batch) error {
		err := pbp.onBatch(ctx, data)
		if err != nil {
			atomic.AddInt32(&hadPermanentErrors, 1)
		}
		return nil
	})
	if err != nil {
		// Only expected if cannot allocate a buffer.
		panic(err)
	}

	err = sub.Receive(ctx, func(ctx context.Context, msg *pubsub.Message) {
		dc.C <- msg
	})
	dc.Close()
	<-dc.DrainC

	switch err {
	case nil:
	case context.DeadlineExceeded:
	default:
		return errors.Annotate(err, "calling receiver").Err()
	}

	if hadPermanentErrors > 0 {
		return errors.New("Cron had non-transient errors. Review logs for details.")
	}

	return nil
}

func normalizeOptions(opts *Options) *Options {
	defaults := defaultOptions()
	if opts == nil {
		return &defaults
	}
	if opts.BatchingPeriod == 0 {
		opts.BatchingPeriod = defaults.BatchingPeriod
	}
	if opts.CronRunTime == 0 {
		opts.CronRunTime = defaults.CronRunTime
	}
	if opts.MaxBatchSize == 0 {
		opts.MaxBatchSize = defaults.MaxBatchSize
	}
	if opts.MaxOutstandingMessages == 0 {
		opts.MaxOutstandingMessages = defaults.MaxOutstandingMessages
	}
	return opts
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
	pbp.Options = normalizeOptions(pbp.Options)
	return nil
}

func (pbp *PullingBatchProcessor) onBatch(ctx context.Context, batch *buffer.Batch) error {
	msgs := make([]*pubsub.Message, len(batch.Data))
	for i := range batch.Data {
		msgs[i] = batch.Data[i].Item.(*pubsub.Message)
	}

	err := pbp.ProcessBatch(ctx, msgs)
	retry := transient.Tag.In(err)
	for _, bi := range batch.Data {
		if retry {
			bi.Item.(*pubsub.Message).Nack()
			continue
		}
		bi.Item.(*pubsub.Message).Ack()
	}

	switch {
	case err == nil:
	case retry:
		// Log and swallow.
		logging.Warningf(ctx, "retry batch due to %s", err)
	default:
		return err
	}

	return nil
}
