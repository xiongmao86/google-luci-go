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

// Package watcher handles updates about tryjobs statuses.
package updater

import (
	"context"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/parallel"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/tryjob"
)

// Register registers the tq task that updates tryjobs.
func Register(tqd *tq.Dispatcher) {
	tqd.RegisterTaskClass(tq.TaskClass{
		ID:        "tryjob-update",
		Prototype: &tryjob.UpdateTryjobTask{},
		Kind:      tq.NonTransactional,
		Queue:     "tryjob-update"})
}

// TryjobNotification embeds an external id and knows how to dismiss or retry
// a notification.
//
// It also carries CV-specific tryjob id that can be used to update the relevant tryjobs.
type TryjobNotification struct {
	tryjob.ExternalID

	internalID common.TryjobID
	Dismiss    func()
	Retry      func()
}

// ScheduleUpdates screens a batch of notifications against datastore,
// and for those that it determines to be for tryjobs of interest, schedules
// tasks to asynchronously check their status and resume the processing of the
// corresponding Run(s).
//
// If there are permanent errors scheduling the update tasks, it will return
// them in a multierror, else it will return nil.
func ScheduleUpdates(ctx context.Context, tjns []*TryjobNotification, tqd *tq.Dispatcher) error {
	setInternalIDS(ctx, tjns)
	// Concurrent calls to tqd.AddTask rpc.
	nWorkers := 16
	if len(tjns) < nWorkers {
		nWorkers = len(tjns)
	}
	return common.MostSevereError(parallel.WorkPool(nWorkers, func(c chan<- func() error) {
		for _, tjn := range tjns {
			tjn := tjn
			if tjn.internalID != 0 {
				c <- func() error {
					err := tqd.AddTask(ctx, &tq.Task{
						Payload: &tryjob.UpdateTryjobTask{ExternalId: string(tjn.ExternalID), TryjobId: int64(tjn.internalID)},
					})
					switch {
					case transient.Tag.In(err):
						// If there is a transient error scheduling the task, just keep retrying.
						logging.Warningf(ctx, "will retry processing %s, transient error: %s", tjn.ExternalID, err)
						tjn.Retry()
						return nil
					default:
						tjn.Dismiss()
					}
					return err
				}
			}
		}
	}))
}

// setInternalIDS sets the id for notifications matching relevant tryjobs.
func setInternalIDS(ctx context.Context, nots []*TryjobNotification) {
	tjms, errs := getTryjobMaps(ctx, nots)
	for i := range tjms {
		switch errs[i] {
		case datastore.ErrNoSuchEntity:
			nots[i].Dismiss()
		case nil:
			nots[i].internalID = tjms[i].InternalID
		default:
			// Assume any other error retrieving the entity from datastore
			// is transient.
			logging.Warningf(ctx, "error (assumed to be transient) while retrieving %s: %s, retrying.", tjms[i].ExternalID.MustURL(), errs[i])
			nots[i].Retry()
		}
	}
}

// getTryjobMaps returns the tryjobMap entities for the given notifications.
//
// It also always returns a multierror.
func getTryjobMaps(ctx context.Context, nots []*TryjobNotification) ([]*tryjobMap, errors.MultiError) {
	tjms := make([]*tryjobMap, 0, len(nots))
	for _, not := range nots {
		tjms = append(tjms, &tryjobMap{ExternalID: not.ExternalID})
	}
	dsErr := datastore.Get(ctx, tjms)
	errs, isMulti := dsErr.(errors.MultiError)
	if !isMulti {
		errs = make(errors.MultiError, len(nots))
		for i := range nots {
			errs[i] = dsErr
		}
	}
	return tjms, errs
}
