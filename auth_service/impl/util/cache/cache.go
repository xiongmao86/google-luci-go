// Copyright 2025 The LUCI Authors.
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

// Package cache implements a lazy-loading cache which can be forcibly
// refreshed.
package cache

import (
	"context"
	"sync"
	"time"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/logging"
)

type Fetcher func(prev any) (updated any, exp time.Duration, err error)

type Capsule struct {
	RetryDelay  time.Duration
	dataLock    sync.RWMutex
	fetchLock   sync.Mutex
	initialized bool
	current     any
	expiration  time.Time
	fetching    bool
}

// Get returns stored value if it is still fresh or refetches it if it's stale.
//
// It may return slightly stale copy if some other goroutine is fetching a new
// copy now. If there's no cached copy at all, bdataLocks until it is retrieved.
//
// Returns an error only when there's no cached copy yet and Fetcher returns
// an error.
//
// If there's an expired cached copy, and Fetcher returns an error when trying
// to refresh it, logs the error and returns the existing cached copy (which is
// stale at this point). We assume callers prefer stale copy over a hard error.
//
// On refetch errors bumps expiration time of the cached copy to RetryDelay
// seconds from now, effectively scheduling a retry at some later time.
// RetryDelay is 5 sec by default.
//
// The passed context is used for logging and for getting time.
func (c *Capsule) Get(ctx context.Context, fetcher Fetcher) (value any, err error) {
	now := clock.Now(ctx)

	// Fast path. Checks a cached value exists and it is still fresh or some
	// goroutine is already updating it (in that case we return a stale copy).
	ok := false
	c.dataLock.RLock()
	if c.initialized && (c.fetching || isFresh(c.expiration, now)) {
		value = c.current
		ok = true
	}
	c.dataLock.RUnlock()
	if ok {
		return
	}

	// Slow path. Check if fetching is required.
	shouldFetch, value, err := c.checkShouldFetch(ctx, fetcher, now)
	if !shouldFetch {
		// Either someone did the fetch already, or the initial fetch failed. In
		// either case 'value' and 'err' are already set, so just return them.
		return
	}

	// 'value' here is currently known value that we are going to refresh. Need
	// to clear the variable to make sure 'defer' below sees nil on panic.
	prev := value
	value = nil

	// The current goroutine won the contest and now is responsible for refetching
	// the value. Do it, but be cautious to fix the state in case of a panic.
	var completed bool
	var exp time.Duration
	c.fetchLock.Lock()
	defer func() {
		c.finishFetch(completed, value, setExpiry(ctx, exp))
		c.fetchLock.Unlock()
	}()

	value, exp, err = fetcher(prev)
	completed = true

	// Log the error and return the previous value, bumping its expiration time by
	// retryDelay to trigger a retry at some later time.
	if err != nil {
		logging.WithError(err).Errorf(ctx, "cache: failed to update instance of %T",
			prev)
		value = prev
		completed = false
		exp = c.retryDelay()
	}
	err = nil

	return
}

func (c *Capsule) checkShouldFetch(ctx context.Context, fetcher Fetcher, now time.Time) (bool, any, error) {
	c.dataLock.Lock()
	defer c.dataLock.Unlock()

	// A cached value exists and it is still fresh? Return it right away. Someone
	// refetched it already.
	if c.initialized && isFresh(c.expiration, now) {
		return false, c.current, nil
	}

	// Fetching the value for the first time ever? Do it under the dataLock
	// because there's nothing to return yet. All goroutines would have to wait
	// for this initial fetch to complete. They'll all block on c.dataLock.RLock()
	// in Get(...).
	if !c.initialized {
		err := c.initializeData(ctx, fetcher)
		if err != nil {
			return false, nil, err
		}
		return false, c.current, nil
	}

	// We have a cached copy but it has expired. Maybe some other goroutine is
	// fetching it already? Return the cached stale copy if so.
	if c.fetching {
		return false, c.current, nil
	}

	// No one is fetching the value now, we should do it. Make other goroutines
	// know we'll be fetching. Return the current value as well, to pass it to
	// the fetch callback.
	c.fetching = true
	return true, c.current, nil
}

func (c *Capsule) finishFetch(completed bool, result any, exp time.Time) {
	c.dataLock.Lock()
	defer c.dataLock.Unlock()
	c.fetching = false
	if completed {
		c.current = result
		c.expiration = exp
	}
}

func (c *Capsule) initializeData(ctx context.Context, fetcher Fetcher) error {
	result, exp, err := fetcher(nil)
	if err != nil {
		return err
	}
	c.initialized = true
	c.current = result
	c.expiration = setExpiry(ctx, exp)
	return nil
}

func (c *Capsule) GetLatest(ctx context.Context, fetcher Fetcher) (value any, err error) {
	c.fetchLock.Lock()
	defer func() {
		c.fetchLock.Unlock()
	}()

	var prev any
	c.dataLock.Lock()
	if !c.initialized {
		defer c.dataLock.Unlock()

		err = c.initializeData(ctx, fetcher)
		if err != nil {
			return nil, err
		}
		return c.current, nil
	}
	prev = c.current
	c.dataLock.Unlock()

	var completed bool
	var exp time.Duration
	defer func() {
		c.finishFetch(completed, value, setExpiry(ctx, exp))
	}()

	value, exp, err = fetcher(prev)
	completed = true

	// Log the error and return the previous value, bumping its expiration time by
	// retryDelay to trigger a retry at some later time.
	if err != nil {
		logging.WithError(err).Errorf(ctx, "cache: failed to update instance of %T",
			prev)
		value = prev
		completed = false
		exp = c.retryDelay()
	}
	err = nil

	return
}

func setExpiry(ctx context.Context, d time.Duration) time.Time {
	if d <= 0 {
		return clock.Now(ctx)
	}
	return clock.Now(ctx).Add(d)
}

func isFresh(expiration, now time.Time) bool {
	return expiration.IsZero() || now.Before(expiration)
}

func (c *Capsule) retryDelay() time.Duration {
	if c.RetryDelay == 0 {
		return 5 * time.Second
	}
	return c.RetryDelay
}
