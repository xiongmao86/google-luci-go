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

package tryjob

import (
	"context"
	"fmt"
	"sync"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/server/tq"
)

type updaterBackend interface {
	// Update should fetch the tryjob given the current entity in Datastore.
	//
	// MUST not modify the given Tryjob object.
	Update(ctx context.Context, saved *Tryjob) (Status, *Result, error)
}

type Updater struct {
	tqd      *tq.Dispatcher
	mutex    sync.Mutex
	backends map[string]updaterBackend
}

// NewUpdater creates a new Updater.
//
// To make it useful, do call RegisterBackend().
func NewUpdater(tqd *tq.Dispatcher) *Updater {
	u := &Updater{tqd: tqd}
	// TODO(robertocn): implement.
	// u.tqd.RegisterTaskClass(...)
	return u
}

// Register a backend for updating Tryjobs.
func (u *Updater) RegisterBackend(kind string, b updaterBackend) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if u.backends == nil {
		u.backends = map[string]updaterBackend{kind: b}
		return
	}
	if _, exists := u.backends[kind]; exists {
		panic(fmt.Errorf("backend %q is already registered", kind))
	}
	u.backends[kind] = b
}

// Schedule dispatches a TQ task to update the given tryjob.
//
// At least one ID must be given.
func (u *Updater) Schedule(ctx context.Context, id common.TryjobID, eid ExternalID) error {
	// TODO(robertocn): implement.
	return nil
}

func (u *Updater) handleTask(ctx context.Context, task *UpdateTryjobTask) error {
	// TODO(robertocn): implement.
	// 1. Load Tryjob.
	// 2. Dispatch to backend.
	// 3. Update && notify Runs, if necessary.
	return nil
}
