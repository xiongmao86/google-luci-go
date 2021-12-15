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

// Package database exports the interface required by the quota library to
// read/write *Quota entries. Provides an in-memory implementation of the
// interface.
package database

import (
	"context"
	"sync"
	"time"

	"go.chromium.org/luci/common/errors"
)

// Quota represents an entry for available quota for a given policy.
type Quota struct {
	// Name is a globally unique name for this entry.
	Name string

	// Resources is the amount of resources available.
	Resources float32

	// Updated is the most recent time this entry was updated.
	Updated time.Time
}

// Interface encapsulates the functionality needed to implement a database layer
// usable by the quota library.
type Interface interface {
	// Tx atomically fetches the *Quota entries associated with the given policy
	// names, invokes a callback for each, passing the policy name and fetched
	// entry, then stores all *Quota entries if none of the callbacks erred. The
	// first time a callback errs, its error is returned as is, without storing
	// anything.
	// Does not fail if *Quota entries don't exist. Intead, callbacks are invoked
	// with the policy name and an empty &Quota{} to be initialized by the
	// callback.
	// Must start a new transaction if necessary, and must not fail if called from
	// within a transaction.
	Tx(context.Context, []string, func(context.Context, string, *Quota) error) error
}

// Ensure Memory implements Interface at compile-time.
var _ Interface = &Memory{}

// Memory holds known *Quota entries in memory.
// Implements Interface. Safe for concurrent use.
type Memory struct {
	// lock is a mutex governing reads/writes to quotas.
	lock sync.RWMutex

	// quotas is a map of entry name to *Quota with that name.
	quotas map[string]*Quota
}

// Tx atomically fetches the *Quota entries associated with the given policy
// names, invokes a callback for each, passing the policy name and fetched
// entry, then stores all *Quota entries if none of the callbacks erred.
//
// The first time a callback errs, its error is returned as is, without storing
// anything. If any *Quota entry doesn't exist, the callback is invoked with
// the policy name and an empty &Quota{} to be initialized by the callback.
func (m *Memory) Tx(ctx context.Context, quotas []string, callback func(context.Context, string, *Quota) error) error {
	m.lock.Lock()
	defer m.lock.Unlock()
	updates := make([]*Quota, 0, len(quotas))
	for i, q := range quotas {
		e, ok := m.quotas[q]
		if ok {
			e = &Quota{
				Name:      e.Name,
				Resources: e.Resources,
				Updated:   e.Updated,
			}
		} else {
			e = &Quota{}
		}
		switch err := callback(ctx, q, e); {
		case err != nil:
			return err
		case e.Name != quotas[i]:
			return errors.Reason("callback attempted to rename %q to %q", quotas[i], e.Name).Err()
		}
		updates = append(updates, e)
	}
	if m.quotas == nil {
		m.quotas = make(map[string]*Quota, len(updates))
	}
	for _, q := range updates {
		m.quotas[q.Name] = q
	}
	return nil
}

// Quotas returns a copy of the internal map of entry names to *Quota. Suitable
// for testing.
func (m *Memory) Quotas() map[string]*Quota {
	m.lock.RLock()
	defer m.lock.RUnlock()
	quotas := make(map[string]*Quota, len(m.quotas))
	for e, q := range m.quotas {
		quotas[e] = &Quota{
			Name:      q.Name,
			Resources: q.Resources,
			Updated:   q.Updated,
		}
	}
	return quotas
}

// NewMemory returns a new Memory initialized with the given quotas.
func NewMemory(quotas []*Quota) Interface {
	m := &Memory{
		quotas: make(map[string]*Quota, len(quotas)),
	}
	for _, q := range quotas {
		m.quotas[q.Name] = q
	}
	return m
}
