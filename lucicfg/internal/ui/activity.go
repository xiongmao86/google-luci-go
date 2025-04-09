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
	"strings"

	"go.chromium.org/luci/common/logging"
)

// Activity represents some process that emits some logging.
//
// There can be multiple activities running at the same time. Their logging will
// be displayed in a coordinated way via an ActivityGroup.
//
// Once installed into a context via SetCurrentActivity it also acts as a logger
// sink in that context.
type Activity struct {
	noop   bool            // if true, do absolutely nothing
	info   ActivityInfo    // static description
	group  *ActivityGroup  // the parent activity group, always set
	logger logging.Factory // the original logger in the context for pass-through logging

	// These fields are protected by the parent's ActivityGroup.mu.
	logMessage string // the last logging message
	spinner    int    // incremented to spin the spinner
	done       bool   // if true, the activity is finished
	err        error  // the error (if any) for the finished activity
}

// ActivityInfo is a description of the activity.
type ActivityInfo struct {
	Package string // the package being worked on (required)
	Version string // the version being worked on (or "" if not important)
}

// NewActivity creates a new activity and registers it in the current activity
// group.
//
// Does nothing (and returns a noop *Activity) if the context doesn't have
// an ActivityGroup set.
func NewActivity(ctx context.Context, info ActivityInfo) *Activity {
	group, _ := ctx.Value(&activityGroupCtxKey).(*ActivityGroup)
	if group == nil {
		return &Activity{noop: true}
	}
	activity := &Activity{
		info:   info,
		group:  group,
		logger: logging.GetFactory(ctx),
	}
	group.addActivity(activity)
	return activity
}

// SetCurrentActivity sets the given activity as the current in the context.
//
// All logging through the returned context will be attributed to this activity.
func SetCurrentActivity(ctx context.Context, a *Activity) context.Context {
	if a.noop {
		return ctx
	}
	return logging.SetFactory(ctx, func(ctx context.Context, lc *logging.LogContext) logging.Logger {
		return &activityLogger{activity: a, callCtx: ctx, lc: lc}
	})
}

// Done finalizes the activity.
func (a *Activity) Done(err error) {
	if !a.noop {
		a.group.updateActivity(func() {
			a.done = true
			a.err = err
		})
	}
}

// logCall is called when there's a logging output into the activity.
func (a *Activity) logCall(ctx context.Context, lc *logging.LogContext, level logging.Level, calldepth int, f string, args []any) {
	processed := a.group.updateActivity(func() {
		a.logMessage = strings.TrimSpace(fmt.Sprintf(f, args...))
	})
	// If the ActivityGroup is already stopped or not enabled at all, forward the
	// message to the regular logger.
	if (!processed || !a.group.cfg.Fancy) && a.logger != nil && level >= lc.Level {
		pfx := a.info.Package
		if a.info.Version != "" {
			pfx += ": " + a.info.Version
		}
		a.logger(ctx, lc).LogCall(level, calldepth+1, "%s: "+f, append([]any{pfx}, args...))
	}
}
