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

package bblistener

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	"cloud.google.com/go/pubsub"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/parallel"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/tryjob"
)

const (
	// NumConcurrentListeners defines the number of Buildbucket Pub/Sub
	// listeners that run concurrently.
	//
	// Increase this value if the notification processing speed can't keep up
	// with the incoming speed.
	NumConcurrentListeners = 5
	// SubscriptionID is the default subscription ID for listening to
	// Buildbucket build updates.
	SubscriptionID = "buildbucket-builds"
	// ListenDuration is how long each listener will running for.
	//
	// This should be in sync with the interval of the cron job that kicks the
	// listener to ensure continuous processing of Buildbucket Pub/Sub events.
	ListenDuration = 5 * time.Minute
)

// This interface encapsulate the communication with tryjob component.
type tryjobNotifier interface {
	ScheduleUpdate(context.Context, common.TryjobID, tryjob.ExternalID) error
}

// Register registers tasks for listener and returns a function to kick off
// `NumConcurrentListeners` listeners.
func Register(tqd *tq.Dispatcher, projectID string, tjNotifier tryjobNotifier) func(context.Context) error {
	_ = tqd.RegisterTaskClass(tq.TaskClass{
		ID:           "listen-bb-pubsub",
		Prototype:    &ListenBBPubsubTask{},
		Queue:        "listen-bb-pubsub",
		Kind:         tq.NonTransactional,
		Quiet:        true,
		QuietOnError: true,
		Handler: func(ctx context.Context, payload proto.Message) error {
			client, err := pubsub.NewClient(ctx, projectID)
			if err != nil {
				return err
			}
			defer func() {
				if err := client.Close(); err != nil {
					logging.Errorf(ctx, "failed to close PubSub client: %s", err)
				}
			}()
			l := &listener{
				pubsubClient: client,
				tjNotifier:   tjNotifier,
			}
			defer l.reportStats(ctx)
			duration := payload.(*ListenBBPubsubTask).GetDuration().AsDuration()
			if duration == 0 {
				duration = ListenDuration
			}
			cctx, cancel := clock.WithTimeout(ctx, duration)
			defer cancel()
			if err := l.start(cctx); err != nil {
				// Never retry the tasks because the listener will be started
				// periodically by the Cron.
				return common.TQIfy{NeverRetry: true}.Error(ctx, err)
			}
			return nil
		},
	})
	return func(ctx context.Context) error {
		return parallel.FanOutIn(func(workCh chan<- func() error) {
			for i := 0; i < NumConcurrentListeners; i++ {
				i := i
				workCh <- func() error {
					return tqd.AddTask(ctx, &tq.Task{
						Title: fmt.Sprintf("listener-%d", i),
						Payload: &ListenBBPubsubTask{
							Duration: durationpb.New(ListenDuration),
						},
					})
				}
			}
		})
	}
}

type listener struct {
	pubsubClient *pubsub.Client
	tjNotifier   tryjobNotifier

	stats       listenerStats
	processedCh chan string // for testing only
}

type listenerStats struct {
	totalProcessedCount, transientErrCount, permanentErrCount int64
}

func (l *listener) start(ctx context.Context) error {
	subscription := l.pubsubClient.Subscription(SubscriptionID)
	return subscription.Receive(ctx, func(ctx context.Context, msg *pubsub.Message) {
		switch err := l.processMsg(ctx, msg); {
		case err == nil:
			msg.Ack()
		case transient.Tag.In(err):
			logging.Warningf(ctx, "encounter transient error when processing buildbucket pubsub message %q; Reason: %s", string(msg.Data), err)
			msg.Nack()
			atomic.AddInt64(&l.stats.totalProcessedCount, 1)
		default:
			logging.Errorf(ctx, "encounter non-transient error when processing  buildbucket pubsub message: %q; Reason: %s", string(msg.Data), err)
			// Dismiss non-transient failure.
			msg.Ack()
			atomic.AddInt64(&l.stats.permanentErrCount, 1)
		}
		atomic.AddInt64(&l.stats.transientErrCount, 1)
		if l.processedCh != nil {
			l.processedCh <- msg.ID
		}
	})
}

// processMsg takes action for the given pubsub build notification message.
func (l *listener) processMsg(ctx context.Context, msg *pubsub.Message) error {
	parsed, err := parseData(ctx, msg.Data)
	if err != nil {
		return err
	}
	eid, err := tryjob.BuildbucketID(parsed.Hostname, parsed.Build.ID)
	if err != nil {
		return err
	}
	// If there are ancestor IDs, then Tryjobs may be created and updates
	// may be scheduled for builds that are not currently tracked.
	if len(parsed.Build.AncestorIDs) > 0 {
		if err := l.processAncestors(ctx, parsed, eid); err != nil {
			return err
		}
		return nil
	}
	// In the normal case (no ancestor IDs), update the build if it's tracked
	// and otherwise ignore it.
	switch id, err := resolveID(ctx, eid); {
	case err != nil:
		return err
	case id != 0:
		return l.tjNotifier.ScheduleUpdate(ctx, id, eid)
	}
	return nil
}

// resolveID looks up exactly one ExternalID, returning 0 if not found.
func resolveID(ctx context.Context, eid tryjob.ExternalID) (common.TryjobID, error) {
	ids, err := tryjob.Resolve(ctx, eid)
	if err != nil {
		return 0, err
	}
	if len(ids) != 1 {
		panic(fmt.Errorf("impossible; requested to resolve 1 external ID %s, got %d", eid, len(ids)))
	}
	return ids[0], nil
}

// processAncestors takes action for ancestor build IDs.
//
// There may be ancestor builds when a build was triggered
// by another build.
//
// Specifically, it may create Tryjob entities and schedule
// updates for those Tryjobs if they may be relevant to CV.
func (l *listener) processAncestors(ctx context.Context, parsed *notificationMessage, notified tryjob.ExternalID) error {
	if len(parsed.Build.AncestorIDs) == 0 {
		return nil
	}
	// These ExternalIDs are ordered by triggering order, e.g.
	// grandparent, parent, child.
	eids, err := ancestorEIDs(parsed)
	if err != nil {
		return err
	}
	// We include the notified build because we may also need to create
	// and update a Tryjob for the notified build.
	eids = append(eids, notified)
	ids, err := tryjob.Resolve(ctx, eids...)
	if err != nil {
		return err
	}
	// If the root build ancestor is not a tracked Tryjob, then none of the
	// descendants can be indirectly-triggered Tryjobs of concern to CV.
	if ids[0] == 0 {
		return nil
	}
	// However, If the root is a tracked Tryjob then any of the descendants
	// might be indirectly-triggered Tryjobs that may be of concern to CV.
	// Create Tryjob entities if necessary and update the ChildrenIDs fields.
	err = datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		tjs, err := createAndFetchTryjobs(ctx, ids, eids)
		if err != nil {
			return err
		}
		return updateChildrenIDs(ctx, tjs)
	}, nil)
	if err != nil {
		return err
	}

	// Schedule an update for each ancestor and the notified build.
	for i, id := range ids {
		eid := eids[i]
		if err := l.tjNotifier.ScheduleUpdate(ctx, id, eid); err != nil {
			return err
		}
	}
	return nil
}

// ancestorEIDs returns ExternalIDs for ancestor builds.
func ancestorEIDs(parsed *notificationMessage) ([]tryjob.ExternalID, error) {
	if len(parsed.Build.AncestorIDs) == 0 {
		return nil, nil
	}
	ret := make([]tryjob.ExternalID, len(parsed.Build.AncestorIDs))
	for i, s := range parsed.Build.AncestorIDs {
		build, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, errors.Annotate(err, "while parsing ancestor build ID %q", s).Err()
		}
		eid, err := tryjob.BuildbucketID(parsed.Hostname, build)
		if err != nil {
			return nil, errors.Annotate(err, "while making ancestor EID for build %d", build).Err()
		}
		ret[i] = eid
	}
	return ret, nil
}

// createAndFetchTryjobs gets or creates and puts new Tryjobs for all EIDs that
// don't have a corresponding internal ID.
//
// Should be called in a transaction. Returns a slice of Tryjobs that should all
// be non-nil.
func createAndFetchTryjobs(ctx context.Context, ids common.TryjobIDs, eids []tryjob.ExternalID) ([]*tryjob.Tryjob, error) {
	toPut := []*tryjob.Tryjob{} // New Tryjobs to create.
	toGet := []*tryjob.Tryjob{} // Tryjobs to fetch as they may be updated.

	// `tjs` is a slice with the same ordering and length as `eids` and `ids`,
	// to be returned.
	tjs := make([]*tryjob.Tryjob, len(ids))
	now := datastore.RoundTime(clock.Now(ctx).UTC())
	for i, id := range ids {
		eid := eids[i]
		var tj *tryjob.Tryjob
		if id == 0 {
			// The created Tryjob is incomplete. This Tryjob can be stored
			// in case it will be used, and the remaining fields should be
			// populated if it is used in a Run.
			tj = &tryjob.Tryjob{
				ExternalID:       eid,
				EVersion:         1,
				EntityCreateTime: now,
				EntityUpdateTime: now,
			}
			toPut = append(toPut, tj)
		} else {
			tj = &tryjob.Tryjob{ID: id}
			toGet = append(toGet, tj)
		}
		tjs[i] = tj
	}
	// Putting new Tryjobs will assign them internal IDs.
	if len(toPut) > 0 {
		if err := datastore.Put(ctx, toGet); err != nil {
			return tjs, err
		}
	}
	if len(toGet) > 0 {
		if err := datastore.Get(ctx, toGet); err != nil {
			return tjs, err
		}
	}
	return tjs, nil
}

// updateChildrenIDs updates the ChildrenIDs fields of Tryjobs and puts them
// in datastore.
//
// It is expected that `tjs` should be populated with non-nil entries. They are
// ordered in order of triggering, e.g. grandparent, parent, child.
func updateChildrenIDs(ctx context.Context, tjs []*tryjob.Tryjob) error {
	for i, tj := range tjs {
		if i < len(tjs)-1 {
			tj.ChildrenIDs = append(tj.ChildrenIDs, tjs[i+1].ID)
		}
	}
	return datastore.Put(ctx, tjs[:len(tjs)-1])
}

// notificationMessage contains expected data from Buildbucket Pub/Sub.
type notificationMessage struct {
	Build    *buildMessage `json:"build"`
	Hostname string        `json:"hostname"`
}

// buildMessage contains parts of the build message inside Buildbucket Pub/Sub
// data that are relevant to CV.
type buildMessage struct {
	ID int64 `json:"id,string"`
	// Note that AncestorIDs is list of string because build IDs are formatted
	// as strings in JSON; however Go json.Unmarshal doesn't support converting
	// JSON list of string to []int64.
	AncestorIDs []string `json:"ancestor_ids,omitempty"`
}

// parseData extracts the relevant information from the Pub/Sub message data.
func parseData(ctx context.Context, data []byte) (*notificationMessage, error) {
	message := &notificationMessage{}
	// Extra fields that are not in the struct are ignored by json.Unmarshal.
	if err := json.Unmarshal(data, message); err != nil {
		return nil, errors.Annotate(err, "while unmarshalling build notification").Err()
	}
	if message.Build == nil || message.Hostname == "" || message.Build.ID == 0 {
		return nil, errors.Reason("missing build details in pubsub message: %s", data).Err()
	}
	return message, nil
}

func (l *listener) reportStats(ctx context.Context) {
	logging.Infof(ctx, "processed %d buildbucket pubsub messages in total. %d of them have transient failure. %d of them have non-transient failure",
		l.stats.totalProcessedCount,
		l.stats.transientErrCount,
		l.stats.permanentErrCount)
	// TODO(yiwzhang): send tsmon metrics. Especially for non-transient count to
	// to alert on.
}
