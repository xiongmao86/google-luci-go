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
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/cv/internal/cvtesting"

	. "github.com/smartystreets/goconvey/convey"
)

func TestPullingBatchProcessor(t *testing.T) {
	Convey("PBP works", t, func() {
		ct := cvtesting.Test{MaxDuration: time.Hour}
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
			AckDeadlineSeconds: 100,
		})

		const quant = time.Second
		const runTime = 10 * quant
		processed := make(chan string, 100)
		defer close(processed)
		// Use this to inject errors.
		batchErrChan := make(chan error, 1)
		defer close(batchErrChan)

		pump := &PullingBatchProcessor{
			ProcessBatch: func(ctx context.Context, msgs []*pubsub.Message) error {
				for _, msg := range msgs {
					processed <- string(msg.Data)
					logging.Debugf(ctx, "Processed %q (batch has %d msgs)", msg.Data, len(msgs))
				}
				select {
				case err := <-batchErrChan:
					logging.Debugf(ctx, "Failing batch with %d msgs with %s", len(msgs), err)
					return err
				default:
					return nil
				}
			},
			ProjectID: projID,
			SubID:     subID,
			Options: Options{
				ProcessDuration: runTime,
				MaxBatchSize:    4,
			},
			// Every time a message is written to the dispatcher channel,
			// advance the clock.
			testOnReceive: func() {
				logging.Debugf(ctx, "testOnReceive start")
				ct.Clock.Add(quant)
				logging.Debugf(ctx, "testOnReceive   end")
			},
		}
		So(pump.Validate(), ShouldBeNil)

		publish := func(n int) stringset.Set {
			logging.Debugf(ctx, "=== Publishing %d messages === ", n)
			out := stringset.New(n)
			for i := 0; i < n; i++ {
				msgStr := fmt.Sprintf("msg%03d", i+1)
				out.Add(msgStr)
				psSrv.Publish(topicName, []byte(msgStr), nil)
				logging.Debugf(ctx, "Published %q", msgStr)
			}
			return out
		}

		receiveAvailable := func(processed <-chan string) stringset.Set {
			out := stringset.New(10)
			for {
				select {
				case pm, stillOpen := <-processed:
					if !stillOpen {
						return out
					}
					out.Add(pm)
				default:
					// channel is empty.
					return out
				}
			}
		}

		startProcess := func() <-chan error {
			done := make(chan error, 1)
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

			logging.Debugf(ctx, "=== Process #1: all should be OK ===")
			processErr := <-startProcess()
			So(processErr, ShouldBeNil)
			received := receiveAvailable(processed)
			So(len(received), ShouldEqual, 10)

			logging.Debugf(ctx, "=== Process #2: a transient error on the first batch ===")
			batchErrChan <- transient.Tag.Apply(fmt.Errorf("transient error"))
			// Nacked message should be re-delivered at the end.
			expectedRetries := 1

			processErr = <-startProcess()
			So(processErr, ShouldBeNil)
			// Ther
			received2 := receiveAvailable(processed)
			So(len(received2), ShouldEqual, 10)
			So(received2.Intersect(received), ShouldBeEmpty)

			// Process execution 3 - single message.
			done := startProcess()
			So(isDone(done), ShouldBeFalse)
			ct.Clock.Add(runTime)
			processErr = <-done
			So(processErr, ShouldBeNil)
			received3 := receiveAvailable(processed)
			So(len(received3), ShouldEqual, 1+expectedRetries)

			// Verify we got all messages processed, regardless of error.
			all := received.Union(received2.Union(received3))
			So(all, ShouldResemble, sent)
		})
	})
}
