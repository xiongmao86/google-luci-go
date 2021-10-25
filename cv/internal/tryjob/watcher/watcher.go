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

// Package watcher handles build notifications from buildbucket.
package watcher

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"cloud.google.com/go/pubsub"
	"github.com/gomodule/redigo/redis"

	v1 "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/dispatcher"
	"go.chromium.org/luci/common/sync/dispatcher/buffer"
	"go.chromium.org/luci/server/redisconn"
	"go.chromium.org/luci/server/tq"

	pubsubutils "go.chromium.org/luci/cv/internal/common/pubsub"
	"go.chromium.org/luci/cv/internal/tryjob"
)

type contextKey string

var tasksAdderContextKey = contextKey("go.chromium.org/luci/cv/internal/tryjob/poller/tasksAdder")

// New creates a pullig batch processor that schedules UpdateTryjobsTask for
// tryjobs that are relevant to CV, by pulling buildbucket build notifications
// from the pubsub subscription specified by projectID and subID.
func New(tqd *tq.Dispatcher, projectID, subID string) (*pubsubutils.PullingBatchProcessor, error) {
	tqd.RegisterTaskClass(tq.TaskClass{
		ID:        "batch-tryjobs-update",
		Prototype: &tryjob.UpdateTryjobsTask{},
		Kind:      tq.NonTransactional,
		Queue:     "batch-tryjobs-update"})

	pump := &pubsubutils.PullingBatchProcessor{
		PreCron: func(ctx context.Context) context.Context {
			return withTasksAdder(ctx, tqd)
		},
		ProcessBatch: func(ctx context.Context, msgs []*pubsub.Message) error {
			tasks := ctx.Value(tasksAdderContextKey).(*dispatcher.Channel)
			return checkBuildNotifications(ctx, msgs, tasks.C)
		},
		PostCron: func(ctx context.Context) {
			tasks := ctx.Value(tasksAdderContextKey).(*dispatcher.Channel)
			tasks.CloseAndDrain(ctx)
		},
		ProjectID: projectID,
		SubID:     subID,
	}
	return pump, pump.Validate()
}

// withTasksAdder puts a dispatcher channel in the context, that schedules
// UpdateTryjobsTasks for the tryjob ids written to it.
func withTasksAdder(ctx context.Context, tqd *tq.Dispatcher) context.Context {
	taskAdder, err := dispatcher.NewChannel(ctx, &dispatcher.Options{
		Buffer: buffer.Options{
			BatchItemsMax: 20,
			BatchAgeMax:   2 * time.Second,
		},
	}, func(data *buffer.Batch) error {
		task := &tryjob.UpdateTryjobsTask{}
		for _, item := range data.Data {
			task.Ids = append(task.Ids, item.Item.(string))
		}
		err := tqd.AddTask(ctx, &tq.Task{
			Payload: task,
			Title:   fmt.Sprintf("Update-%d-tryjobs", len(task.Ids)),
		})
		if err != nil {
			logging.Errorf(ctx, "Error adding %s: %s", task, err)
		}
		return err
	})
	if err != nil {
		// Only if unable to allocate buffer.
		panic(err)
	}
	return context.WithValue(ctx, tasksAdderContextKey, &taskAdder)
}

// checkBuildNotifications screens build ids from a batch of buildbucket
// notifications against redis, and puts matching tryjob ids in the given
// channel.
func checkBuildNotifications(ctx context.Context, msgs []*pubsub.Message, ch chan<- interface{}) error {
	var pendingErrs errors.MultiError
	eids := make([]tryjob.ExternalID, len(msgs))
	var err error
	for i, msg := range msgs {
		eids[i], err = getBuildIDFromPubsubMessage(ctx, msg)
		if err != nil {
			// save these for later s.t. we don't stop processing messages in the batch.
			pendingErrs = append(pendingErrs, err)
		}
	}

	allKeys := make([]interface{}, len(eids))
	for i, eid := range eids {
		allKeys[i] = tryjobRedisKey(eid)
	}

	conn, err := redisconn.Get(ctx)
	if err != nil {
		return transient.Tag.Apply(err)
	}
	defer func() {
		if err := conn.Close(); err != nil {
			// Shrug.
			logging.Infof(ctx, "error when closing redis connection: %s", err)
		}
	}()

	strs, err := redis.Strings(conn.Do("MGET", allKeys...))
	if err != nil {
		return transient.Tag.Apply(err)
	}

	if len(strs) != len(allKeys) {
		return errors.New("redis responded to an MGET with the wrong number of values", transient.Tag)
	}
	for _, s := range strs {
		if s != "" {
			ch <- s
		}
	}
	if len(pendingErrs) == 0 {
		return nil
	}
	return pendingErrs
}

const tryjobRelevantPrefix = "tryjob-relevant"

func tryjobRedisKey(p tryjob.ExternalID) string {
	return fmt.Sprintf("%s:%s", tryjobRelevantPrefix, p)
}

type buildMessage struct {
	Build    *v1.LegacyApiCommonBuildMessage `json:"build"`
	Hostname string                          `json:"hostname"`
}

func getBuildIDFromPubsubMessage(ctx context.Context, msg *pubsub.Message) (tryjob.ExternalID, error) {
	buildJSON, err := base64.StdEncoding.DecodeString(string(msg.Data))
	if err != nil {
		return "", errors.Annotate(err, "while decoding pubsub message").Err()
	}
	build := &buildMessage{}
	if err := json.Unmarshal([]byte(buildJSON), build); err != nil {
		return "", errors.Annotate(err, "while unmarshalling build notification").Err()
	}

	if build.Build == nil || build.Hostname == "" || build.Build.Id == 0 {
		return "", errors.New("missing build notification")
	}
	return tryjob.MustBuildbucketID(build.Hostname, build.Build.Id), nil
}
