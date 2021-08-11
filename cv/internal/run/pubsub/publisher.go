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

// Package pubsub implements utility functions for publishing Run events to Cloud PubSub.
package pubsub

import (
	"context"

	"go.chromium.org/luci/server/tq"

	commonpb "go.chromium.org/luci/cv/api/common/v1"
	pubsubpb "go.chromium.org/luci/cv/api/pubsub/v1"
	"go.chromium.org/luci/cv/internal/run"
)

const (
	v1RunEndedTopic     = "v1.run_ended"
	v1RunEndedTaskClass = "v1-publish-run-ended"
)

// Publisher publishes run event messages into Cloud PubSub topics.
type Publisher struct {
	tqd *tq.Dispatcher
}

// NewPublisher creates a new Publisher and register TaskClasses for run events.
func NewPublisher(tqd *tq.Dispatcher) *Publisher {
	p := &Publisher{tqd}
	tqd.RegisterTaskClass(tq.TaskClass{
		ID:           v1RunEndedTaskClass,
		Topic:        v1RunEndedTopic,
		Prototype:    &pubsubpb.RunEnded{},
		Kind:         tq.Transactional,
		Quiet:        true,
		QuietOnError: true,
	})
	return p
}

// RunEnded schedules a task to publish a RunEnded message.
func (s *Publisher) RunEnded(ctx context.Context, run *run.Run) error {
	return s.tqd.AddTask(ctx, &tq.Task{
		Payload: &pubsubpb.RunEnded{
			Run: &commonpb.Run{
				Id:       run.ID.PublicID(),
				Status:   run.Status,
				Eversion: int64(run.EVersion),
			},
		},
	})
}
