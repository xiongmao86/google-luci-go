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

// Package messagepump provides a generic way to filter and batch pubsub pull
// notifications.
package messagepump

import (
	"context"
	"time"

	"cloud.google.com/go/pubsub"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/sync/dispatcher"
	"go.chromium.org/luci/common/sync/dispatcher/buffer"
	"go.chromium.org/luci/server/router"
)

// MessagePump pulls notifications from a pubsub subscription,
// applies a custom test to each, batches those that pass the filter,
// calls a custom process function on each batch.
type MessagePump struct {
	// Filter is a quick function to determine whether the given pubsub message
	// is relevant or not.
	// - if it returns true, the message will be added to a batch for later
	//   processing,
	// - if it returns false, the message will be acknowledged s.t. pubsub does
	//   not deliver it again
	// - if it returns an error, the message will be negatively-acknowledged
	//   so that the message is redelivered soon.
	Filter FilterFunc

	// ProcessBatch is a function to handle one batch of messages (in the form
	// of a buffer.Batch of *pubsub.Message).
	// The messages are not yet acknowledged when they are passed to this
	// function, but will be right after if the call does not return an error.
	// If the function determines it cannot handle a given message, and wants
	// it retried, it _must_ negatively acknowledge the message.
	ProcessBatch ProcessBatchFunc

	// ProjectID is the project id for the subscription below.
	ProjectID string

	// SubID is the id of the pubsub subscription to pull messages from.
	// It must exist.
	SubID string

	// Cron endpoint is the path set up in cron.yaml to periodically be hit to
	// keep the polling going. (once per minute suggested.)
	CronEndpoint string

	// Optional
	Options *MessagePumpOptions
	MW      router.MiddlewareChain

	rec Receiver
}

type Receiver func(context.Context, func(context.Context, *pubsub.Message)) error

type MessagePumpOptions struct {
	BatchingPeriod time.Duration
	PumpLifetime   time.Duration
	MaxBatchSize   int
}

type FilterFunc func(context.Context, *pubsub.Message) (bool, error)

type ProcessBatchFunc func(context.Context, *buffer.Batch) error

func normalizeOptions(opts *MessagePumpOptions) *MessagePumpOptions {
	defaults := defaultMessagePumpOptions()
	if opts == nil {
		return defaults
	}
	if opts.BatchingPeriod == 0 {
		opts.BatchingPeriod = defaults.BatchingPeriod
	}
	if opts.PumpLifetime == 0 {
		opts.PumpLifetime = defaults.PumpLifetime
	}
	if opts.MaxBatchSize == 0 {
		opts.MaxBatchSize = defaults.MaxBatchSize

	}
	return opts
}

func defaultMessagePumpOptions() *MessagePumpOptions {
	return &MessagePumpOptions{
		BatchingPeriod: 5 * time.Second,
		PumpLifetime:   10 * time.Minute,
		MaxBatchSize:   20,
	}
}

func (mp *MessagePump) Cron(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, mp.Options.PumpLifetime)
	defer cancel()
	client, err := pubsub.NewClient(ctx, mp.ProjectID)
	if err != nil {
		return err
	}
	sub := client.Subscription(mp.SubID)
	sub.ReceiveSettings.Synchronous = true
	// Since this is intended to be a distributed poller, do not pull too many
	// messages	off of pubsub to avoid starving concurrent pollers.
	// Not too many: Five batches worth. Chosen by fair dice roll.
	// TODO(you): Make this one of MessagePumpOptions, keep this as default.
	sub.ReceiveSettings.MaxOutstandingMessages = 5 * mp.Options.MaxBatchSize
	mp.rec = sub.Receive
	mp.loop(ctx)
	return nil
}

func (mp *MessagePump) loop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			mp.poll(ctx)
		}
	}
}

// MockPoll is used for testing.
//
// It simulates receiving the given messages from pubsub.
func (mp *MessagePump) MockPoll(ctx context.Context, msgs []*pubsub.Message) {
	mp.rec = func(c context.Context, f func(context.Context, *pubsub.Message)) error {
		for _, msg := range msgs {
			f(ctx, msg)
		}
		return nil
	}
	mp.poll(ctx)
}

func (mp *MessagePump) poll(ctx context.Context) {
	if mp.rec == nil {
		panic("impossible: .poll() called on a pump with no receiver")
	}
	dc, err := dispatcher.NewChannel(ctx, &dispatcher.Options{
		Buffer: buffer.Options{
			BatchItemsMax: mp.Options.MaxBatchSize,
		},
	}, func(data *buffer.Batch) error {
		err := mp.ProcessBatch(ctx, data)
		if err == nil {
			for _, bi := range data.Data {
				bi.Item.(*pubsub.Message).Ack()
			}
		}
		return err
	})
	defer dc.CloseAndDrain(ctx)
	if err != nil {
		// Only expected if cannot allocate a buffer.
		panic(err)
	}

	xCtx, cancel := context.WithTimeout(ctx, mp.Options.BatchingPeriod)
	defer cancel()
	err = mp.rec(xCtx, func(ctx context.Context, msg *pubsub.Message) {
		batchIt, err := mp.Filter(ctx, msg)
		switch {
		case err != nil:
			msg.Nack()
		case batchIt:
			dc.C <- msg
		default:
			msg.Ack()
		}
	})
	if err != nil {
		logging.Errorf(ctx, "%s", errors.Annotate(err, "calling receiver").Err())
	}
}

// Validate checks missing required fields and normalizes options.
func (mp *MessagePump) Validate() error {
	if mp.ProjectID == "" {
		return errors.Reason("MessagePump.ProjectID is required").Err()
	}
	if mp.SubID == "" {
		return errors.Reason("MessagePump.SubID is required").Err()
	}
	if mp.CronEndpoint == "" {
		return errors.Reason("MessagePump.CronEndpoint is required").Err()
	}
	if mp.Filter == nil {
		return errors.Reason("MessagePump.Filter is required").Err()
	}
	if mp.ProcessBatch == nil {
		return errors.Reason("MessagePump.ProcessBatch is required").Err()
	}
	mp.Options = normalizeOptions(mp.Options)
	return nil
}
