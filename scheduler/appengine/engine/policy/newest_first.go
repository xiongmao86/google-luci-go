// Copyright 2023 The LUCI Authors.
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

package policy

import (
	"time"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/scheduler/appengine/internal"
)

// NewestFirstPolicy instantiates new NEWEST_FIRST policy function.
//
// It takes the most newly added pending triggers and creates invocations
// for them. It also discards triggers that have been pending for a long time.
func NewestFirstPolicy(maxConcurrentInvs int, pendingTimeout time.Duration) (Func, error) {
	switch {
	case maxConcurrentInvs <= 0:
		return nil, errors.Reason("max_concurrent_invocations should be positive").Err()
	case pendingTimeout <= 0:
		return nil, errors.Reason("max_pending_time should be positive").Err()
	}

	return func(env Environment, in In) (out Out) {
		slots := maxConcurrentInvs - len(in.ActiveInvocations)
		switch {
		case len(in.Triggers) == 0:
			return // nothing new to launch
		case slots <= 0:
			env.DebugLog(
				"Max concurrent invocations is %d and there's %d running => refusing to launch more",
				maxConcurrentInvs, len(in.ActiveInvocations))
			return // maxed all available slots
		}
		println("policy", len(in.Triggers))

		// Split the list into what we're going to discard and what's going to be invoked.
		// Start by assuming we're discarding everything, then find the true split point.
		discard, invoke := in.Triggers, []*internal.Trigger{}
		for i, t := range in.Triggers {
			// We can stop iterating once we see a trigger that hasn't exceeded the maximum
			// pending time, because the triggers list is sorted from least to most recent.
			if pendingTime := in.Now.Sub(t.Created.AsTime()); pendingTime < pendingTimeout {
				discard, invoke = in.Triggers[:i], in.Triggers[i:]
				break
			}
		}
		out.Discard = discard

		// Prune emit down to just the most recent triggers that'll fit into slots.
		if len(invoke) > slots {
			invoke = invoke[len(invoke)-slots:]
		}

		// Create requests for everything left on the invoke list.
		for _, t := range invoke {
			// One trigger maps to one request. There's no batching here.
			req := RequestBuilder{env: env}
			req.FromTrigger(t)
			req.IncomingTriggers = []*internal.Trigger{t}
			req.TriggeredBy = identity.Identity(t.EmittedByUser)

			// Add the request to the request list.
			out.Requests = append(out.Requests, req.Request)
		}

		return
	}, nil
}
