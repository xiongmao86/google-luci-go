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

package runsemaphore

import (
	"context"
	"fmt"
	"time"

	"github.com/gomodule/redigo/redis"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/redisconn"
)

const defaultTTL = 5 * time.Minute

type SemaphoreResponse struct {
	Granted           bool
	CurrentGrantStart time.Time
	NextRetry         time.Time
	Cancel            func()
}

// Get attempts to reserve the slot for the given taskKind for the given Run.
//
// If the slot is available, the response's Granted field will be true, and its
// Cancel field should be called as soon as the caller is done with the slot.
//
// If the slot is not available, the response will suggest a time in the future
// when to next try getting the slot. This time will first of the following to be
// in the future:
//  - 1 second after the slot was last taken
//  - 5 seconds after the slot was last taken
//  - 25 seconds after the slot was last taken
//  - and so on, until the maximum which will be the the maximum "lease" of the
//    slot.
// This is intended to deduplicate retries by making all target a common ETA.
func Get(ctx context.Context, taskKind, runID string) (*SemaphoreResponse, error) {
	ret := &SemaphoreResponse{}
	conn, err := redisconn.Get(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "getting redis connection for run semaphore").Err()
	}
	key := fmt.Sprintf("semaphore/%s/%s", taskKind, runID)
	prospectiveGrantTime := time.Now().UTC().UnixNano()
	/*
			A lua script would basically:
			- If the key does not exist, set it to the prospectiveGrantTime with TTL, return prospectiveGrantTime
		    - If the key exists return its value
	*/
	script := "TODO"
	grantTime, err := redis.Int64(conn.Do(script))
	switch {
	case err != nil:
		return nil, errors.Annotate(err, "getting semaphore").Err()
	case grantTime != prospectiveGrantTime:
		// The semaphore is taken. Wait until 1s, 5s, 25s or 125s after it was
		// leased, the first that hasn't happened yet.
		// this should help to deduplicate any retries by setting their eta to
		// a common time.
		for delta := time.Second; delta < defaultTTL; delta *= 5 {
			if grantTime+delta.Nanoseconds() > prospectiveGrantTime {
				ret.NextRetry = time.UnixMicro(grantTime).Add(delta)
				return ret, nil
			}
		}
		ret.NextRetry = time.UnixMicro(grantTime).Add(defaultTTL).Add(time.Second)
	default:
		// The semaphore is free
		ret.CurrentGrantStart = time.UnixMicro(prospectiveGrantTime)
		ret.Granted = true
		ret.Cancel = func() {
			cancelGrant(ctx, key, prospectiveGrantTime)
		}

	}
	return ret, nil
}

func cancelGrant(ctx context.Context, key string, val int64) {
	conn, err := redisconn.Get(ctx)
	if err != nil {
		logging.Errorf(ctx, "could not cancel grant %s, due to %s", key, err)
		return
	}
	/*
	  script should unset the key if its value is equal to val
	*/
	script := "TODO"
	if _, err = conn.Do(script); err != nil {
		logging.Errorf(ctx, "could not cancel grant %s, due to %s", key, err)
	}
}
