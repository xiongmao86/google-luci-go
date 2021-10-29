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

package pubsub

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"cloud.google.com/go/pubsub"
	"cloud.google.com/go/pubsub/pstest"
	pubsubpb "google.golang.org/genproto/googleapis/pubsub/v1"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/cv/internal/cvtesting"

	. "github.com/smartystreets/goconvey/convey"
)

func TestPullingBatchProcessor(t *testing.T) {
	Convey("PBP works", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()

		// Start test pubsub, create topic and subscription.
		topicID, projID, subID := "all-builds", "some-project", "some-sub-id"
		subName := fmt.Sprintf("projects/%s/subscriptions/%s", projID, subID)
		topicName := fmt.Sprintf("projects/%s/topics/%s", projID, topicID)
		psSrv := pstest.NewServer()
		defer func() { _ = psSrv.Close() }()
		_ = os.Setenv("PUBSUB_EMULATOR_HOST", psSrv.Addr)
		_, _ = psSrv.GServer.CreateTopic(ctx, &pubsubpb.Topic{Name: topicName})
		_, _ = psSrv.GServer.CreateSubscription(ctx, &pubsubpb.Subscription{
			Name:               subName,
			Topic:              topicName,
			AckDeadlineSeconds: 10,
		})

		quant := time.Second
		runTime := 10 * quant
		processed := make(chan *pubsub.Message, 1000)
		// Use this to inject errors.
		batchErr := make(chan error, 1)

		pump := &PullingBatchProcessor{
			ProcessBatch: func(ctx context.Context, msgs []*pubsub.Message) error {
				for _, msg := range msgs {
					cp := &pubsub.Message{}
					// copying because nacking the message (as done for transient errors)
					// will delete it.
					*cp = *msg
					processed <- cp
				}
				select {
				case err := <-batchErr:
					return err
				default:
					return nil
				}
			},
			ProjectID: projID,
			SubID:     subID,
			Options: Options{
				ProcessDuration: runTime,
				// To prevent a single run of Process() from fetching more
				// messages than we'll let it process.
				MaxOutstandingMessages: 10,
			},
			// Every time a message is written to the dispatcher channel,
			// advance the clock.
			onReceive: func() {
				ct.Clock.Add(quant)
			},
		}
		So(pump.Validate(), ShouldBeNil)

		publish := func(n int) stringset.Set {
			out := stringset.New(10)
			for i := 0; i < n; i++ {
				msgStr := fmt.Sprintf("msg%d", i)
				out.Add(msgStr)
				psSrv.Publish(topicName, []byte(msgStr), nil)
			}
			return out
		}

		receiveAvailable := func(processed <-chan *pubsub.Message) stringset.Set {
			out := stringset.New(10)
			for {
				select {
				case pm, stillOpen := <-processed:
					if !stillOpen {
						return out
					}
					out.Add(string(pm.Data))
				default:
					// channel is empty.
					return out
				}
			}
		}

		startProcess := func() <-chan error {
			done := make(chan error)
			go func() {
				defer close(done)
				done <- pump.Process(ctx)
			}()
			return done
		}

		isDone := func(ch <-chan error) bool {
			<-time.After(time.Second / 10)
			select {
			case <-ch:
				return true
			default:
				return false
			}
		}

		Convey("Three batches: two full plus one.", func() {
			sent := publish(21)

			// Process execution 1 - full.
			processErr := <-startProcess()
			So(processErr, ShouldBeNil)
			received := receiveAvailable(processed)
			So(len(received), ShouldEqual, 10)

			processErrAssertion := ShouldBeNil
			finalBatch := 1
			Convey("No errors", func() {
			})
			Convey("Transient error", func() {
				batchErr <- transient.Tag.Apply(fmt.Errorf("transient error"))
				// Nacked message should be re-delivered on the last batch.
				finalBatch = 2
			})
			Convey("Permanent error", func() {
				batchErr <- fmt.Errorf("permanent error")
				// The batch with a permanent error should surface the error.
				//
				// s.t. e.g. a cron request fails with 5XX and metrics/alerts
				// know about it.
				processErrAssertion = ShouldBeError
			})

			// Process execution 2 - first batch will return error depending on
			// active Convey path.
			processErr = <-startProcess()
			So(processErr, processErrAssertion)
			received2 := receiveAvailable(processed)
			So(len(received2), ShouldEqual, 10)

			// Process execution 3 - single message.
			done := startProcess()
			So(isDone(done), ShouldBeFalse)
			ct.Clock.Add(runTime)
			processErr = <-done
			So(processErr, ShouldBeNil)
			received3 := receiveAvailable(processed)
			So(len(received3), ShouldEqual, finalBatch)

			// Verify we got all messages processed, regardless of error.
			all := received.Union(received2.Union(received3))
			So(all, ShouldResemble, sent)
		})
	})
}
