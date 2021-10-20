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

// Package poller handles build notifications from buildbucket.
package poller

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sync"

	"cloud.google.com/go/pubsub"

	v1 "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/sync/dispatcher/buffer"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/common/messagepump"
	"go.chromium.org/luci/cv/internal/tryjob"
)

func New(tqd *tq.Dispatcher, projectID, subID string) (*messagepump.MessagePump, error) {
	tqd.RegisterTaskClass(tq.TaskClass{
		ID:        "batch-tryjob-update",
		Prototype: &tryjob.UpdateTryjobsTask{},
		Kind:      tq.FollowsContext,
		Queue:     "batch-tryjob-update"})
	enqueuer := &batchTryjobUpdateEnqueuer{tqd: tqd}
	mp := &messagepump.MessagePump{
		Filter:       relevantTryjobFilter(enqueuer.externalIDToCVTryjobID, &enqueuer.mapLock).Filter,
		ProcessBatch: enqueuer.enqueue,
		ProjectID:    projectID,
		SubID:        subID,
	}
	return mp, mp.Validate()
}

const tryjobRelevantPrefix = "tryjob-relevant"

func tryjobRedisKey(p tryjob.ExternalID) string {
	return fmt.Sprintf("%s:%s", tryjobRelevantPrefix, p)
}

func relevantTryjobFilter(mapping map[string]string, lock sync.Locker) *messagepump.BatchingRedisFilter {
	return &messagepump.BatchingRedisFilter{
		GetKey: func(c context.Context, m *pubsub.Message) string {
			bid := getBuildIDFromPubsubMessage(c, m)
			if bid == "" {
				return string(bid)
			}
			return tryjobRedisKey(bid)
		},
		EvalVal: func(ctx context.Context, key, val string) (bool, error) {
			if key != "" {
				lock.Lock()
				mapping[key] = val
				lock.Unlock()
			}
			return val != "", nil
		},
	}
}

type buildMessage struct {
	Build    *v1.LegacyApiCommonBuildMessage
	Hostname string `json:"hostname"`
}

func getBuildIDFromPubsubMessage(ctx context.Context, msg *pubsub.Message) tryjob.ExternalID {

	buildJSON, err := base64.StdEncoding.DecodeString(string(msg.Data))
	if err != nil {
		logging.Errorf(ctx, "Error while decoding pubsub push payload: %s", err)
		return ""
	}
	build := &buildMessage{}
	if err := json.Unmarshal([]byte(buildJSON), build); err != nil {
		logging.Errorf(ctx, "Error while unmarshalling build message: %s", err)
		return ""
	}

	if build.Build == nil || build.Hostname == "" || build.Build.Id == 0 {
		return ""
	}
	return tryjob.MustBuildbucketID(build.Hostname, build.Build.Id)

}

type batchTryjobUpdateEnqueuer struct {
	tqd *tq.Dispatcher

	// externalIDToCVTryjobID maps ExternalIDs to CV Tryjob IDs.
	externalIDToCVTryjobID map[string]string
	// mapLock guards writing on the map above.
	mapLock sync.RWMutex
}

func (e *batchTryjobUpdateEnqueuer) enqueue(ctx context.Context, data *buffer.Batch) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if len(data.Data) == 0 {
		return nil
	}
	allIds := []byte{}
	task := &tryjob.UpdateTryjobsTask{}
	var bid tryjob.ExternalID
	for _, bi := range data.Data {
		bid = getBuildIDFromPubsubMessage(ctx, bi.Item.(*pubsub.Message))
		e.mapLock.RLock()
		tjid := e.externalIDToCVTryjobID[string(bid)]
		e.mapLock.RUnlock()
		task.Ids = append(task.Ids, tjid)
		allIds = append(allIds, []byte(bid)...)
	}
	return e.tqd.AddTask(ctx, &tq.Task{
		Payload:          task,
		DeduplicationKey: string(allIds),
		Title:            fmt.Sprintf("Update-%d-tryjobs-including-%s", len(task.Ids), bid),
	})
}
