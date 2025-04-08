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
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/term"

	"go.chromium.org/luci/common/logging"
)

var (
	activityGroupCtxKey = "lucicfg.internal.ui.ActivityGroup"
)

// Activity represents a single-threaded activity that emits some logging.
//
// Once installed into a context via NewActivity it also acts as a logger sink
// in that context.
type Activity struct {
	noop      bool            // if true, do absolutely nothing
	subject   string          // the subject of the activity, static
	operation string          // the operation performed over the subject, static
	group     *ActivityGroup  // the parent activity group, always set
	logger    logging.Factory // the original logger in the context for pass-through

	// These fields are protected by the parent's ActivityGroup.mu.
	logMessage string        // the last logging message
	logLevel   logging.Level // the last logging level
	done       bool          // if true, the activity is finished
}

// NewActivity creates a new activity and sets it as the current in the context.
//
// All logging through the context will be attributed to this activity.
//
// Does nothing (and returns a noop *Activity) if the context doesn't have
// *ActivityGroup set.
func NewActivity(ctx context.Context, subject, operation string) (*Activity, context.Context) {
	group, _ := ctx.Value(&activityGroupCtxKey).(*ActivityGroup)
	if group == nil {
		return &Activity{noop: true}, ctx
	}

	activity := &Activity{
		subject:   subject,
		operation: operation,
		group:     group,
		logger:    logging.GetFactory(ctx),
	}
	group.addActivity(activity)

	return activity, logging.SetFactory(ctx, func(ctx context.Context, lc *logging.LogContext) logging.Logger {
		return &activityLogger{activity: activity, callCtx: ctx, lc: lc}
	})
}

// Done finalizes the activity.
func (a *Activity) Done(err error) {
	if !a.group.Fancy {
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

// log is called when there's a logging output into the activity.
func (a *Activity) log(ctx context.Context, lc *logging.LogContext, level logging.Level, calldepth int, f string, args []any) {
	switch {
	case a.group.forwardLogging():
		if a.logger != nil && level >= lc.Level {
			a.logger(ctx, lc).LogCall(level, calldepth+1,
				"%s: %s: "+f,
				append([]any{a.subject, a.operation}, args...))
		}
	case a.group.Fancy && level > logging.Debug:
		msg := fmt.Sprintf(f, args...)
		a.group.updateActivity(func() {
			a.logMessage = msg
			a.logLevel = level
		})
	}
}

// ActivityGroup is a group of related activities running at the same time.
//
// All activities in an ActivityGroup are displayed together in a nicely
// formatted way.
type ActivityGroup struct {
	Fancy bool     // if true, use fancy terminal output instead of plain logging
	Term  *os.File // a terminal for fancy output (unused if Fancy == false)

	stopped atomic.Bool
	wake    chan struct{} // wakes up/stops the rendering goroutine
	done    chan struct{} // closed when the rendering goroutine exits

	mu     sync.Mutex
	active []*Activity

	// These are updated exclusively from the inner goroutine and don't need any
	// synchronization.
	linesToRedraw int
	termWidth     int
	termCheck     time.Time
}

// WithActivityGroup returns a new context with the given activity group set.
func WithActivityGroup(ctx context.Context, group *ActivityGroup) context.Context {
	return context.WithValue(ctx, &activityGroupCtxKey, group)
}

// Start launches a goroutine that updates the activity group state.
func (ag *ActivityGroup) Start() {
	if !ag.Fancy {
		return
	}
	ag.wake = make(chan struct{}, 100)
	ag.done = make(chan struct{})
	go func() {
		defer close(ag.done)
		for {
			select {
			case <-time.After(50 * time.Millisecond):
				ag.renderFancy(true)
			case _, open := <-ag.wake:
				ag.renderFancy(false)
				if !open {
					return
				}
			}
		}
	}()
}

// Stop finishes running the goroutine that updates the activity group state.
func (ag *ActivityGroup) Stop() {
	if !ag.Fancy || ag.stopped.Load() {
		return
	}
	close(ag.wake)
	<-ag.done
	ag.stopped.Store(true)
}

// forwardLogging returns true if activities should just forward log messages
// to the default context logger.
func (ag *ActivityGroup) forwardLogging() bool {
	return !ag.Fancy || ag.stopped.Load()
}

func (ag *ActivityGroup) addActivity(a *Activity) {
	ag.mu.Lock()
	defer ag.mu.Unlock()
	ag.active = append(ag.active, a)
	select {
	case ag.wake <- struct{}{}:
	default:
	}
}

func (ag *ActivityGroup) updateActivity(cb func()) {
	ag.mu.Lock()
	defer ag.mu.Unlock()
	cb()
	select {
	case ag.wake <- struct{}{}:
	default:
	}
}

func (ag *ActivityGroup) renderFancy(advance bool) {
	// Throttle how often terminal.GetSize is called since it's not clear how
	// heavy it is (but it is clear that the terminal's width doesn't change
	// often).
	if ag.termCheck.IsZero() || time.Since(ag.termCheck) > time.Second {
		ag.termCheck = time.Now()
		ag.termWidth, _, _ = term.GetSize(int(ag.Term.Fd()))
		if ag.termWidth == 0 {
			ag.termWidth = 100
		}
	}

	// Snapshot the current state, update spinners, stop tracking completed
	// activities.
	lines := ag.refresh(advance, ag.termWidth)

	// Move the cursor up to start overwriting previously written lines.
	if ag.linesToRedraw > 0 {
		fmt.Fprintf(ag.Term, "\033[%dA", ag.linesToRedraw)
	}

}

func (ag *ActivityGroup) refresh(advance bool, width int) []activityLine {
	ag.mu.Lock()
	defer ag.mu.Unlock()

	// Render all progress lines and figure out which of them are still running.
	type activityLine struct {
		activity *fancyActivity
		line     string // rendered progress line
		active   bool   // false if will never ever change again
	}
	lines := make([]activityLine, len(s.activities))
	for i, activity := range s.activities {
		line, active := activity.renderLine(advance, width)
		lines[i] = activityLine{activity, line, active}
	}

}

// padRight pads an ASCII string with spaces on the right to make it l bytes long.
func padRight(s string, l int) string {
	if len(s) < l {
		return s + strings.Repeat(" ", l-len(s))
	}
	return s
}

////////////////////////////////////////////////////////////////////////////////

// activityLogger forwards messages to the given activity.
type activityLogger struct {
	activity *Activity
	callCtx  context.Context     // a context of a particular logging call
	lc       *logging.LogContext // a logging context at the logging call
}

func (l *activityLogger) Debugf(fmt string, args ...any) {
	l.LogCall(logging.Debug, 1, fmt, args)
}

func (l *activityLogger) Infof(fmt string, args ...any) {
	l.LogCall(logging.Info, 1, fmt, args)
}

func (l *activityLogger) Warningf(fmt string, args ...any) {
	l.LogCall(logging.Warning, 1, fmt, args)
}

func (l *activityLogger) Errorf(fmt string, args ...any) {
	l.LogCall(logging.Error, 1, fmt, args)
}

func (l *activityLogger) LogCall(level logging.Level, calldepth int, f string, args []any) {
	l.activity.log(l.callCtx, l.lc, level, calldepth+1, f, args)
}
