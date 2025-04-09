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

// Package ui implements a simple terminal UI for showing concurrent operations.
//
// Used to display the process of loading of remote packages.
package ui

import (
	"context"
	"fmt"

	"go.chromium.org/luci/common/logging"
)

// Activity represents some process that emits some logging.
//
// There can be multiple activities running at the same time. Their logging will
// be displayed in a coordinated way via an ActivityGroup.
//
// Once installed into a context via NewActivity it also acts as a logger sink
// in that context.
type Activity struct {
	noop      bool            // if true, do absolutely nothing
	subject   string          // the subject of the activity, static
	operation string          // the operation performed over the subject, static
	group     *ActivityGroup  // the parent activity group, always set
	logger    logging.Factory // the original logger in the context for pass-through logging

	// These fields are protected by the parent's ActivityGroup.mu.
	logMessage string        // the last logging message
	logLevel   logging.Level // the last logging level
	done       bool          // if true, the activity is finished
	spinner    int           // incremented to spin the spinner
}

// NewActivity creates a new activity and sets it as the current in the context.
//
// All logging through the context will be attributed to this activity.
//
// Does nothing (and returns a noop *Activity) if the context doesn't have
// an ActivityGroup set.
func NewActivity(ctx context.Context, subject, operation string) (*Activity, context.Context) {
	group, _ := ctx.Value(&activityGroupCtxKey).(*ActivityGroup)
	if group == nil {
		return &Activity{noop: true}, ctx
	}

	activity := &Activity{
		subject:    subject,
		operation:  operation,
		group:      group,
		logger:     logging.GetFactory(ctx),
		logMessage: "starting",
		logLevel:   logging.Info,
	}
	group.addActivity(activity)

	return activity, logging.SetFactory(ctx, func(ctx context.Context, lc *logging.LogContext) logging.Logger {
		return &activityLogger{activity: activity, callCtx: ctx, lc: lc}
	})
}

// Done finalizes the activity.
func (a *Activity) Done(err error) {
	if a.noop {
		return
	}
	a.group.updateActivity(func() {
		a.done = true
		if err == nil {
			a.logMessage = "done"
			a.logLevel = logging.Info
		} else {
			a.logMessage = err.Error()
			a.logLevel = logging.Error
		}
	})
}

// logCall is called when there's a logging output into the activity.
func (a *Activity) logCall(ctx context.Context, lc *logging.LogContext, level logging.Level, calldepth int, f string, args []any) {
	processed := a.group.updateActivity(func() {
		if level > logging.Debug {
			a.logMessage = fmt.Sprintf(f, args...)
			a.logLevel = level
		}
	})
	// If the ActivityGroup is already stopped or not enabled at all, forward the
	// message to the regular logger.
	if (!processed || !a.group.cfg.Fancy) && a.logger != nil && level >= lc.Level {
		a.logger(ctx, lc).LogCall(level, calldepth+1, "%s: %s: "+f, append([]any{a.subject, a.operation}, args...))
	}
}
