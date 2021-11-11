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
	"testing"
	"time"

	"cloud.google.com/go/pubsub"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/cv/internal/cvtesting"

	. "github.com/smartystreets/goconvey/convey"
)

func TestPullingBatchProcessor(t *testing.T) {
	t.Parallel()
	Convey("PBP works ", t, func() {
		ct := cvtesting.Test{MaxDuration: time.Hour}
		ctx, cancel := ct.SetUp()
		defer cancel()

		psSrv, err := NewTestPSServer(ctx)
		defer func() { _ = psSrv.Close() }()
		So(err, ShouldBeNil)

		processed := make(chan string, 100)
		defer close(processed)

		// Use this to inject errors.
		batchErrChan := make(chan error, 1)
		defer close(batchErrChan)

		pump := &PullingBatchProcessor{
			ProcessBatch: makeTestProcessBatch(processed, batchErrChan),
			ProjectID:    psSrv.ProjID,
			SubID:        psSrv.SubID,
			client:       psSrv.Client,
		}

		Convey("with non-erroring payloads", func() {
			So(pump.Validate(), ShouldBeNil)

			var nMessages int
			// Test with one message, a single almost full batch, a full batch, more than one batch.
			for _, nMessages = range []int{1, 19, 20, 21} {
				Convey(fmt.Sprintf("%d messages", nMessages), func() {})
			}
			sent := psSrv.PublishTestMessages(nMessages)
			expected := len(sent)
			received := make(stringset.Set, len(sent))

			processCtx, cancelProcess := context.WithCancel(ctx)
			done := runWithContextInSeparateGoroutine(processCtx, pump.process)
			for len(received) < expected {
				received.Add(<-processed)
			}

			// There should be no more messages in processed.
			select {
			case msg := <-processed:
				panic(fmt.Sprintf("This test fails because there should be no more messages in this channel, but there was %q", msg))
			default:
			}
			cancelProcess()
			So(<-done, ShouldBeNil)
			So(received, ShouldResemble, sent)
		})

		Convey("With error", func() {
			// Configure the pump to handle one message at a time s.t. a single
			// batch results in the injected error.
			pump.Options.MaxBatchSize = 1
			pump.Options.ConcurrentBatches = 1
			So(pump.Validate(), ShouldBeNil)

			var processingError error
			var expected int
			var processErrorAssertion, messageSetAssertion func(actual interface{}, expected ...interface{}) string
			Convey("permanent", func() {
				processingError = fmt.Errorf("non-transient error")
				// We only expect one message. One of them should fail.
				expected = 1
				// The error should be surfaced by .Process()
				processErrorAssertion = ShouldBeError
				// The received messages should not resemble the sent ones.
				// Namely, there should be one fewer messages.
				messageSetAssertion = ShouldNotResemble
			})
			Convey("transient", func() {
				processingError = transient.Tag.Apply(fmt.Errorf("transient error"))
				// We still expect both messages to be received. The first one should be retried.
				expected = 2
				// The error should not be surfaced by .Process()
				processErrorAssertion = ShouldBeNil
				// The received messages should resemble the sent ones.
				messageSetAssertion = ShouldResemble
			})

			// Publish two messages.
			sent := psSrv.PublishTestMessages(2)
			// Inject error to be returned by the processing of the first
			// batch-of-one-message.
			batchErrChan <- processingError

			// Run the pump.
			processCtx, cancelProcess := context.WithCancel(ctx)
			done := runWithContextInSeparateGoroutine(processCtx, pump.process)

			// Receive exactly `expected` distinct messages
			received := make(stringset.Set, expected)
			for len(received) < expected {
				received.Add(<-processed)
			}

			// There should be no more messages in the channel.
			select {
			case msg := <-processed:
				panic(fmt.Sprintf("This test fails because there should be no more messages in this channel, but there was %q", msg))
			default:
			}
			cancelProcess()

			// Check that the pump surfaced (or not) the error, as appropriate.
			So(<-done, processErrorAssertion)

			// Check that the received and sent messages are equal (or not), as appropriate.
			So(received, messageSetAssertion, sent)
		})

		Convey("Can enforce runTime", func() {
			pump.Options.MaxBatchSize = 1
			pump.Options.ConcurrentBatches = 1
			So(pump.Validate(), ShouldBeNil)

			// Publish a lot of messages
			sent := psSrv.PublishTestMessages(100)
			received := make(stringset.Set, len(sent))
			go func() {
				// As soon as the first message is processed, move the clock past the runTime deadline.
				for {
					select {
					case <-ctx.Done():
						return
					case msg, stillOpen := <-processed:
						if !stillOpen {
							return
						}
						ct.Clock.Add(pump.Options.ProcessDuration)
						received.Add(msg)
					}
				}
			}()

			done := runWithContextInSeparateGoroutine(ctx, pump.process)
			select {
			case <-time.After(10 * time.Second):
				panic("This test failed because .Process() did not respect .runTime")
			case err := <-done:
				So(err, ShouldBeNil)
			}
			So(received, ShouldHaveLength, 1)
		})
	})
}

func runWithContextInSeparateGoroutine(ctx context.Context, payload func(context.Context) error) <-chan error {
	done := make(chan error, 1)
	go func() {
		defer close(done)
		done <- payload(ctx)
	}()
	return done
}

// makeTestProcessBatch returns a trivial batch processing function (a closure).
//
// It puts every message in the given output channel, and if an error is
// available at batchErrChan, returns that instead of nil.
func makeTestProcessBatch(processed chan<- string, batchErrChan <-chan error) func(ctx context.Context, msgs []*pubsub.Message) error {
	return func(ctx context.Context, msgs []*pubsub.Message) error {
		for _, msg := range msgs {
			processed <- string(msg.Data)
		}
		select {
		case err := <-batchErrChan:
			return err
		default:
			return nil
		}
	}
}
