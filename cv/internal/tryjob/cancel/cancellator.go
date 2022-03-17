// Copyright 2022 The LUCI Authors.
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

package cancel

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
)

const CancelStaleTaskClass = "cancel-stale-tryjobs"

// Cancellator is patterned after Updater to support multiple tryjob backends.
type Cancellator struct {
	tqd *tq.Dispatcher

	// guards backends map.
	rwmutex  sync.RWMutex
	backends map[string]cancellatorBackend
}

func NewCancellator(tqd *tq.Dispatcher) *Cancellator {
	c := &Cancellator{
		tqd: tqd,
	}
	c.tqd.RegisterTaskClass(tq.TaskClass{
		ID:        CancelStaleTaskClass,
		Prototype: &tryjob.CancelStaleTryjobsTask{},
		Queue:     "cancel-stale-tryjobs",
		Kind:      tq.Transactional,
		Handler: func(ctx context.Context, payload proto.Message) error {
			return common.TQifyError(ctx, c.handleTask(ctx, payload.(*tryjob.CancelStaleTryjobsTask)))
		},
	})
	return c
}

// RegisterBackend registers a backend.
//
// Panics if backend for the same kind is already registered.
func (c *Cancellator) RegisterBackend(b cancellatorBackend) {
	kind := b.Kind()
	if strings.ContainsRune(kind, '/') {
		panic(fmt.Errorf("backend %T of kind %q must not contain '/'", b, kind))
	}
	c.rwmutex.Lock()
	defer c.rwmutex.Unlock()
	if _, exists := c.backends[kind]; exists {
		panic(fmt.Errorf("backend %q is already registered", kind))
	}
	c.backends[kind] = b
}

func (c *Cancellator) handleTask(ctx context.Context, task *tryjob.CancelStaleTryjobsTask) error {
	switch {
	case task.PreviousMinEquivPatchset == task.CurrentMinEquivPatchset:
		// Expect reuse.
		return nil
	case task.PreviousMinEquivPatchset > task.CurrentMinEquivPatchset:
		panic(fmt.Errorf("patchset numbers expected to increase monotonically"))
	}
	atOrAfter := tryjob.MakeCLPatchset(common.CLID(task.GetClid()), int32(task.GetPreviousMinEquivPatchset()))
	before := tryjob.MakeCLPatchset(common.CLID(task.GetClid()), int32(task.GetCurrentMinEquivPatchset()))
	q := datastore.NewQuery(tryjob.TryjobKind).Gte("CLPatchsets", atOrAfter).Lt("CLPatchsets", before)
	// The task should be safe to re-run even if it makes partial progress.
	// If the cancellation succeeded but the entity was not successfully
	// updated, on the next run the cancellation should be a no-op and the
	// entity update will be tried again.
	// Any tryjobs that are successfully cancelled and their entities updated
	// will not appear en subsequent runs of the query, ensuring progress.
	return datastore.Run(ctx, q, func(tj *tryjob.Tryjob) error {
		switch ended, err := c.AllWatchingRunsEnded(ctx, tj); {
		case err != nil:
			return err
		case !ended:
		case ended:
			be, err := c.backendFor(tj)
			if err != nil {
				return err
			}
			err = be.CancelTryjob(ctx, tj)
			if err != nil {
				return err
			}
			tj.Status = tryjob.Status_CANCELLED
			return datastore.Put(ctx, tj)
		}
		return nil
	})
}

// cancellatorBackend is implemented by tryjobs backends, e.g. buildbucket.
type cancellatorBackend interface {
	// Kind identifies the backend
	//
	// It's also the first part of the Tryjob's ExternalID, e.g. "buildbucket".
	// Must not contain a slash.
	Kind() string
	// CancelTryjob should cancel the tryjob given.
	//
	// MUST not modify the given Tryjob object.
	// If the tryjob was already cancelled, it should not return an error.
	CancelTryjob(ctx context.Context, tj *tryjob.Tryjob) error
}

// AllWatchingRunsEnded checks if all of the runs that are watching the given
// tryjob have ended.
func (c *Cancellator) AllWatchingRunsEnded(ctx context.Context, tryjob *tryjob.Tryjob) (bool, error) {
	runs, errs := run.LoadRunsFromIDs(tryjob.AllWatchingRuns()...).Do(ctx)
	for i, r := range runs {
		switch {
		case errs[i] == datastore.ErrNoSuchEntity:
			return false, errors.Annotate(errs[i], "Tryjob is associated with a non-existent Run").Err()
		case errs[i] != nil:
			return false, errs[i]
		case !run.IsEnded(r.Status):
			return false, nil
		}
	}
	return true, nil
}

func (c *Cancellator) backendFor(t *tryjob.Tryjob) (cancellatorBackend, error) {
	kind, err := t.ExternalID.Kind()
	if err != nil {
		return nil, err
	}
	c.rwmutex.RLock()
	defer c.rwmutex.RUnlock()
	if b, exists := c.backends[kind]; exists {
		return b, nil
	}
	return nil, errors.Reason("%q backend is not supported", kind).Err()
}
