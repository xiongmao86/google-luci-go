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
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/tq"
	"golang.org/x/sync/errgroup"

	"go.chromium.org/luci/cv/internal/tryjob"
)

// Knobs

// MaxOutstanding is the max number of notifications to lease at one given time.
// In case of a crash, we'll delay the processing of up to these many messages
// by however long the lease expiration is.
const MaxOutstanding = 100

// MaxDelay how long to batch interesting notifications for.
var MaxDelay = 5 * time.Second

// SurvivalFactor controls the likelihood that a poller will stop if it doesn't
// receive MinReceived messages in a MaxDelay period.
const SurvivalFactor = 2

// MinReceived is the minimum number of messages that a poller has to receive in a
// MaxDelay to keeppolling; if not met, there is a chance of 1 in SurvivalFactor
// that the poller will stop.
const MinReceived = 5

// MaxLoopDuration is the maximum age of a poller under continuous load.
// If the poller reaches this age, it will unconditionally stop.
// This, along with the frequency of the cron that calls /cron/tryjob/poller
// set an upper bound to the number of concurrent pollers.
var MaxLoopDuration = 600 * time.Second

// MaxBuildsPerTask is up to how many interesting builds to batch in a single TQ
// task for batch-querying buildbucket.
const MaxBuildsPerTask = 20

// TODO(robertocn): Use command line flag.
// SubID is the id of the existing subscription to pull from.
const SubID = "all-bb-builds"

type startTimeContextKey int

func InstallHandlers(srv *server.Server) {
	m := router.NewMiddlewareChain(
		func(c *router.Context, next router.Handler) {
			c.Context = context.WithValue(c.Context, startTimeContextKey(0), clock.Now(c.Context))
			next(c)
		})
	srv.Routes.GET("/cron/tryjob/poller", m, func(c *router.Context) {
		PollingLoop(c.Context, srv.Options.CloudProject)
	})
}

func PollingLoop(ctx context.Context, projectID string) {
	ctx, cancel := context.WithTimeout(ctx, MaxLoopDuration)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		n, err := poll(ctx, projectID)
		if err != nil {
			logging.Errorf(ctx, "while polling: %s", err)
		}
		if n < MinReceived {
			if rand.Intn(2) == 0 {
				break
			}
		}

	}
}

func poll(ctx context.Context, projectID string) (int, error) {
	client, err := pubsub.NewClient(ctx, projectID)
	if err != nil {
		return 0, fmt.Errorf("pubsub.NewClient: %v", err)
	}
	defer client.Close()

	sub := client.Subscription(SubID)
	sub.ReceiveSettings.Synchronous = true
	sub.ReceiveSettings.MaxOutstandingMessages = MaxOutstanding

	var receivedMessageCount uint32
	interesting := make(chan msgAndBuild, MaxBuildsPerTask)

	eg, ctx := errgroup.WithContext(ctx)
	eg.Go(
		func() error {
			task := &tryjob.UpdateTryjobsTask{}
			unacked := make([]*pubsub.Message, 0, MaxBuildsPerTask)
			allIds := make([]byte, 0)
			for mnb := range interesting {
				unacked = append(unacked, mnb.msg)
				task.Ids = append(task.Ids, mnb.build)
				allIds = append(allIds, []byte(fmt.Sprintf("%d", mnb.build))...)
				if len(task.Ids) >= MaxBuildsPerTask {
					dedupKey := string(allIds)
					err := tq.AddTask(ctx, &tq.Task{
						Payload:          task,
						DeduplicationKey: dedupKey,
						Title:            fmt.Sprintf("Update %d tryjobs including %d", len(task.Ids), task.Ids[0]),
					})
					if err != nil {
						for _, msg := range unacked {
							msg.Nack()
						}
						return err
					}
					for _, msg := range unacked {
						msg.Ack()
					}
					task = &tryjob.UpdateTryjobsTask{}
					unacked = unacked[:0]
					allIds = allIds[:0]
				}
			}
			if len(task.Ids) > 0 {
				dedupKey := string(allIds)
				err := tq.AddTask(ctx, &tq.Task{
					Payload:          task,
					DeduplicationKey: dedupKey,
					Title:            fmt.Sprintf("Update %d tryjobs including %d", len(task.Ids), task.Ids[0]),
				})
				if err != nil {
					for _, msg := range unacked {
						msg.Nack()
					}
					return err
				}
				for _, msg := range unacked {
					msg.Ack()
				}
			}
			return nil
		})

	eg.Go(func() error {
		// Pull for up to MaxDelay
		xCtx, cancel := context.WithTimeout(ctx, MaxDelay)
		defer cancel()
		err = sub.Receive(xCtx, func(ctx context.Context, msg *pubsub.Message) {
			atomic.AddUint32(&receivedMessageCount, 1)
			buildJson := make([]byte, 0)
			_, err := base64.StdEncoding.Decode(buildJson, msg.Data)
			if err != nil {
				logging.Errorf(ctx, "Error while decoding pubsub push payload: %s", err)
				msg.Ack()
				return
			}
			build := &buildMessage{}
			if err := json.Unmarshal(buildJson, build); err != nil {
				logging.Errorf(ctx, "Error while unmarshalling build message: %s", err)
				msg.Ack()
				return
			}
			switch isRelevant, err := tryjob.CheckRelevant(ctx, build.Build.Id); {
			case err != nil:
				logging.Errorf(ctx, "Error checking for build on redis: %s", err)
				msg.Nack() // Retry.
				return
			case isRelevant:
				// Defer acknowledging the message until after a TQ task for it has been scheduled.
				interesting <- msgAndBuild{msg, build.Build.Id}
			default:
				msg.Ack()
			}
		})
		close(interesting)
		return err
	})
	return int(receivedMessageCount), eg.Wait()
}

type buildMessage struct {
	Build    *v1.LegacyApiCommonBuildMessage
	Hostname string `json:"hostname"`
}

// Keep these two together to avoid having to re-json-parse the message,
// and keep a handle to the msg's .Ack() method.
type msgAndBuild struct {
	msg   *pubsub.Message
	build int64
}
