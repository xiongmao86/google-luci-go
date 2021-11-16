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
package bbwatcher

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"cloud.google.com/go/pubsub"

	v1pb "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"

	pubsubutils "go.chromium.org/luci/cv/internal/common/pubsub"
	"go.chromium.org/luci/cv/internal/tryjob"
)

// New creates a pullig batch processor that schedules UpdateTryjobsTask for
// tryjobs that are relevant to CV, by pulling buildbucket build notifications
// from the pubsub subscription specified by projectID and subID.
func New(tqd *tq.Dispatcher, projectID, subID string) (*pubsubutils.PullingBatchProcessor, error) {
	tqd.RegisterTaskClass(tq.TaskClass{
		ID:        "tryjob-update",
		Prototype: &tryjob.UpdateTryjobTask{},
		Kind:      tq.NonTransactional,
		Queue:     "tryjob-update"})

	pump := &pubsubutils.PullingBatchProcessor{
		ProcessBatch: func(ctx context.Context, msgs []*pubsub.Message) error {
			return ingestBuildNotifications(ctx, msgs, tqd)
		},
		ProjectID: projectID,
		SubID:     subID,
	}
	return pump, pump.Validate()
}

// ingestBuildNotifications screens a batch of notifications against datastore,
// and for those that it determines to be for tryjobs of interest, schedules
// tasks to asynchronously check their status and resume the processing of the
// corresponding Run(s).
func ingestBuildNotifications(ctx context.Context, msgs []*pubsub.Message, tqd *tq.Dispatcher) error {
	if len(msgs) == 0 {
		return nil
	}

	a := &acker{}

	tjms := make([]*tryjob.TryjobMap, 0, len(msgs))
	// msgIndex maps the index of a given entity in the slice of tryjobMaps to
	// the index of its corresponding message in the slice of messages.
	msgIndex := make([]int, len(msgs))

	for i, msg := range msgs {
		var eid tryjob.ExternalID
		eid, err := getBuildIDFromPubsubMessage(ctx, msg)
		if err != nil {
			a.doneWithMessage(ctx, msg, err)
			continue
		}
		tjms = append(tjms, &tryjob.TryjobMap{ExternalID: eid})
		msgIndex[len(tjms)-1] = i
	}

	// when tjms is a slice of 1 element, datastore.Get returns a single error (not a multi-error).
	err := datastore.Get(ctx, tjms)
	errs, isMulti := err.(errors.MultiError)
	if !isMulti {
		errs = errors.NewMultiError(err)
	}
	if len(errs) != len(tjms) {
		panic(fmt.Sprintf("Expected %d errors, got %d", len(tjms), len(errs)))
	}

	for i, tjm := range tjms {
		msg, err := msgs[msgIndex[i]], errs[i]
		if err == nil {
			err = tqd.AddTask(ctx, &tq.Task{
				Payload: &tryjob.UpdateTryjobTask{ExternalId: string(tjm.ExternalID), TryjobId: int64(tjm.InternalID)},
			})
		}
		a.doneWithMessage(ctx, msg, err)
	}
	return a.AsError()
}

// acker knows to nack messages when the error is transient, and ack them otherwise.
//
// It also accumulates non-transient errors in its embedded MultiError.
type acker struct {
	errors.MultiError
}

func (a *acker) doneWithMessage(ctx context.Context, msg *pubsub.Message, err error) {
	switch {
	case err == datastore.ErrNoSuchEntity:
		// Unintesresting build.
	case transient.Tag.In(err):
		logging.Warningf(ctx, "will retry processing %s, transient error: %s", msg.ID, err)
		msg.Nack()
		return
	case err != nil:
		logging.Errorf(ctx, "stop processing %s, permantent error: %s", msg.ID, err)
		a.MaybeAdd(err)
	}
	msg.Ack()
}

type buildMessage struct {
	Build    *v1pb.LegacyApiCommonBuildMessage `json:"build"`
	Hostname string                            `json:"hostname"`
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
		return "", errors.Reason("missing build details in pubsub message: %s", buildJSON).Err()
	}
	return tryjob.BuildbucketID(build.Hostname, build.Build.Id)
}
