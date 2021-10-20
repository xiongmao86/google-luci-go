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
	"math/rand"
	"sync/atomic"
	"time"

	"cloud.google.com/go/pubsub"

	v1 "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/sync/dispatcher"
	"go.chromium.org/luci/common/sync/dispatcher/buffer"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/tryjob"
)

// Knobs

// maxOutstanding is the max number of notifications to lease at one given time.
// In case of a crash, we'll delay the processing of up to these many messages
// by however long the lease expiration is.
const maxOutstanding = 100

// maxDelay how long to batch interesting notifications for.
var maxDelay = 5 * time.Second

// survivalFactor controls the likelihood that a poller will stop if it doesn't
// receive minReceived messages in a maxDelay period.
const survivalFactor = 2

// minReceived is the minimum number of messages that a poller has to receive in a
// maxDelay to keep polling; if not met, there is a chance of 1 in survivalFactor
// that the poller will stop.
const minReceived = 5

// maxLoopDuration is the maximum age of a poller under continuous load.
// If the poller reaches this age, it will unconditionally stop.
// This, along with the frequency of the cron that calls /cron/tryjob/poller
// set an upper bound to the number of concurrent pollers.
var maxLoopDuration = 600 * time.Second

// maxBuildsPerTask is up to how many interesting builds to batch in a single TQ
// task for batch-querying buildbucket.
const maxBuildsPerTask = 20

// TODO(robertocn): Use command line flag/terraform
// SubID is the id of the existing subscription to pull from.
const SubID = "all-bb-builds"

type poller struct {
	// Use these instead of constants directly s.t. tests can override.
	maxDelay, maxLoopDuration                     time.Duration
	survivalFactor, minReceived, maxBuildsPerTask int

	// Mockable stubs.
	r          receiver        // To mock pubsub.
	c          closer          // To mock pubsub.
	isRelevant relevantChecker // To mock redis.
	tqd        *tq.Dispatcher  // To mock tq.
}

func pollerDefaults() *poller {
	return &poller{
		maxDelay:         maxDelay,
		survivalFactor:   survivalFactor,
		maxLoopDuration:  maxLoopDuration,
		maxBuildsPerTask: maxBuildsPerTask,
		minReceived:      minReceived,
		isRelevant:       tryjob.CheckRelevant,
		tqd:              &tq.Default,
	}
}

type closer interface {
	Close() error
}
type receiver interface {
	Receive(context.Context, func(context.Context, *pubsub.Message)) error
}
type relevantChecker func(context.Context, int64) (bool, error)

// To deserialize buildbucket's pubsub notifications
type buildMessage struct {
	Build    *v1.LegacyApiCommonBuildMessage
	Hostname string `json:"hostname"`
}

// Keep these two together to both avoid having to re-json-parse the message,
// and keep a handle to the msg's .Ack() method.
type msgAndBuild struct {
	msg   *pubsub.Message
	build int64
}

// InstallHandler installs the polling endpoint to be hit by cron.
func InstallHandlers(srv *server.Server) {
	// TODO(robertocn): Do we need any special middleware here?
	srv.Routes.GET("/cron/tryjob/poller", router.NewMiddlewareChain(), func(c *router.Context) {
		p, err := newPubsubPoller(c.Context, srv.Options.CloudProject)
		if p != nil && p.c != nil {
			defer p.c.Close()
		}
		if err != nil {
			logging.Errorf(c.Context, "error when creating a poller: %s", err)
			c.Writer.WriteHeader(500)
			return
		}
		err = p.pollingLoop(c.Context)
		if err != nil {
			logging.Errorf(c.Context, "error when polling pubsub: %s", err)
			c.Writer.WriteHeader(500)
			return
		}
	})
}

// newPubsubPoller reates a poller with default options and initializes its
// pubsub client.
func newPubsubPoller(ctx context.Context, projectID string) (*poller, error) {
	ret := pollerDefaults()

	client, err := pubsub.NewClient(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("pubsub.NewClient: %v", err)
	}
	ret.c = client

	sub := client.Subscription(SubID)
	sub.ReceiveSettings.Synchronous = true
	sub.ReceiveSettings.MaxOutstandingMessages = maxOutstanding
	ret.r = sub

	return ret, nil
}

// pollingLoop runs p.poll until maxLoopDuration elapses or received messages
// are few enough (less than minReceived in one maxDelay cycle) that it stops
// with a probability of 1:survivalFactor.
func (p *poller) pollingLoop(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, p.maxLoopDuration)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		n, err := p.poll(ctx)
		if err != nil {
			return err
		}
		if n < p.minReceived {
			if rand.Intn(p.survivalFactor) == 0 {
				break
			}
		}
	}
	return nil
}

// poll receives messages from the poller's pubsub subscription for maxDelay
// and checks each against isRelevant(). Those found to be relevant are sent to
// a dispatcher channel, which in turn schedules tasks of up to maxBuildsPerTask
// builds.
func (p *poller) poll(ctx context.Context) (int, error) {
	var receivedMessageCount uint32
	dc, err := dispatcher.NewChannel(ctx, &dispatcher.Options{
		Buffer: buffer.Options{
			BatchItemsMax: p.maxBuildsPerTask,
		},
	}, func(data *buffer.Batch) error {
		if len(data.Data) == 0 {
			return nil
		}
		allIds := []byte{}
		task := &tryjob.UpdateTryjobsTask{}
		for _, bi := range data.Data {
			mnb := bi.Item.(msgAndBuild)
			task.Ids = append(task.Ids, mnb.build)
			allIds = append(allIds, []byte(fmt.Sprintf("%d", mnb.build))...)
		}
		err := p.tqd.AddTask(ctx, &tq.Task{
			Payload:          task,
			DeduplicationKey: string(allIds),
			Title:            fmt.Sprintf("Update-%d-tryjobs-including-%d", len(task.Ids), task.Ids[0]),
		})
		if err != nil {
			return err
		}
		for _, bi := range data.Data {
			bi.Item.(msgAndBuild).msg.Ack()
		}
		return nil
	})
	if err != nil {
		return int(receivedMessageCount), err
	}

	// Pull for up to MaxDelay
	xCtx, cancel := context.WithTimeout(ctx, p.maxDelay)
	defer cancel()
	err = p.r.Receive(xCtx, func(ctx context.Context, msg *pubsub.Message) {
		atomic.AddUint32(&receivedMessageCount, 1)

		buildJSON, err := base64.StdEncoding.DecodeString(string(msg.Data))
		if err != nil {
			logging.Errorf(ctx, "Error while decoding pubsub push payload: %s", err)
			msg.Ack()
			return
		}
		build := &buildMessage{}
		if err := json.Unmarshal([]byte(buildJSON), build); err != nil {
			logging.Errorf(ctx, "Error while unmarshalling build message: %s", err)
			msg.Ack()
			return
		}
		switch isRelevant, err := p.isRelevant(ctx, build.Build.Id); {
		case err != nil:
			logging.Errorf(ctx, "Error checking for build on redis: %s", err)
			msg.Nack() // Retry.
			return
		case isRelevant:
			// Defer acknowledging the message until after a TQ task for it has been scheduled.
			dc.C <- msgAndBuild{msg, build.Build.Id}
		default:
			msg.Ack()
		}
	})
	dc.CloseAndDrain(ctx)
	return int(receivedMessageCount), err
}
