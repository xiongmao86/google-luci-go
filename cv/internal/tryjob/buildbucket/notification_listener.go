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

package buildbucket

import (
	"context"
	"encoding/base64"
	"encoding/json"

	"cloud.google.com/go/pubsub"

	v1pb "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/parallel"

	"go.chromium.org/luci/cv/internal/common"
	pubsubutils "go.chromium.org/luci/cv/internal/common/pubsub"
	"go.chromium.org/luci/cv/internal/tryjob"
)

// This interface is implemented by tryjob.Updater, but can be mocked in this
// package for testing.
type scheduler interface {
	Schedule(context.Context, common.TryjobID, tryjob.ExternalID) error
}

// NewListener creates a pullig batch processor that pulls BB build
// notifications from the pubsub subscription specified by projectID and subID,
// and when they concern a tryjob corresponding to one of our Runs, schedules
// tasks to notify the appropriate run manager.
func NewListener(updater scheduler, projectID, subID string) (*pubsubutils.PullingBatchProcessor, error) {
	listener := &pubsubutils.PullingBatchProcessor{
		ProcessBatch: processNotificationBatch(updater),
		ProjectID:    projectID,
		SubID:        subID,
	}
	if err := listener.Validate(); err != nil {
		return nil, err
	}
	return listener, nil
}

func processNotificationBatch(updater scheduler) func(context.Context, []*pubsub.Message) error {
	return func(ctx context.Context, msgs []*pubsub.Message) error {
		errs := make(errors.MultiError, len(msgs))
		poolErr := parallel.WorkPool(min(8, len(msgs)), func(work chan<- func() error) {
			eids := make([]tryjob.ExternalID, len(msgs))
			for i := range eids {
				eids[i], errs[i] = getBuildIDFromPubsubMessage(ctx, msgs[i])
			}

			ids, resolveErrs := tryjob.Resolve(ctx, eids...)
			for i := range ids {
				// Update the multierror.
				if errs[i] == nil && resolveErrs[i] != nil {
					errs[i] = resolveErrs[i]
				}
				i := i
				work <- func() error {
					if ids[i] != 0 && errs[i] == nil {
						errs[i] = updater.Schedule(ctx, ids[i], eids[i])
					}
					switch {
					case errs[i] == nil:
						msgs[i].Ack()
					case transient.Tag.In(errs[i]):
						logging.Warningf(ctx, "transient error in scheduling update to %q: %s", eids[i], errs[i])
						msgs[i].Nack()
					default:
						common.LogError(ctx, errs[i])
						msgs[i].Ack()
					}
					return nil
				}
			}
		})
		if poolErr != nil {
			panic(poolErr)
		}
		return common.MostSevereError(errs)
	}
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
func min(i, j int) int {
	if i < j {
		return i
	}
	return j
}
