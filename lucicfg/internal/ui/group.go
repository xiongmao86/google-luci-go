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

package ui

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/term"

	"go.chromium.org/luci/common/logging"
)

var (
	configCtxKey        = "lucicfg.internal.ui.Config"
	activityGroupCtxKey = "lucicfg.internal.ui.ActivityGroup"
)

// Config lives in the context and defines how activities are displayed.
type Config struct {
	Fancy bool     // if true, use fancy terminal output instead of plain logging
	Term  *os.File // a terminal for fancy output (unused if Fancy == false)
}

// WithConfig configures how activities will be displayed.
func WithConfig(ctx context.Context, cfg Config) context.Context {
	return context.WithValue(ctx, &configCtxKey, cfg)
}

// ActivityGroup is a group of related activities running at the same time.
//
// All activities in an ActivityGroup are displayed together in a nicely
// formatted way.
type ActivityGroup struct {
	cfg      Config
	starting func() // called right after first activity is registered

	wake chan struct{} // wakes up/stops the rendering goroutine
	done chan struct{} // closed when the rendering goroutine exits

	mu      sync.Mutex
	active  []*Activity
	started bool // true if already started
	stopped bool // true if already stopped => cannot be started again
}

// renderState is updated exclusively from the inner rendering goroutine.
type renderState struct {
	linesToRedraw int
	termWidth     int
	termCheck     time.Time
}

// NewActivityGroup returns a new context with a new started activity group.
//
// Call context.CancelFunc when all activities are finished and no new
// activities are expected. This will finalize the activity group and cancel
// the context (to make sure no new activities can run in the finalize group).
func NewActivityGroup(ctx context.Context, title string) (context.Context, context.CancelFunc) {
	cfg, _ := ctx.Value(&configCtxKey).(Config)

	group := &ActivityGroup{
		cfg:      cfg,
		starting: func() { logging.Infof(ctx, "%s", title) },
		wake:     make(chan struct{}, 1000),
		done:     make(chan struct{}),
	}

	ctx = context.WithValue(ctx, &activityGroupCtxKey, group)
	ctx, cancel := context.WithCancel(ctx)

	return ctx, func() {
		group.stop()
		cancel()
	}
}

// ensureRunningLocked launches a goroutine that constantly re-renders
// the activity group state.
func (ag *ActivityGroup) ensureRunningLocked() {
	if ag.started {
		return
	}
	ag.started = true
	if ag.starting != nil {
		ag.starting()
	}
	if !ag.cfg.Fancy {
		return
	}
	go func() {
		defer close(ag.done)
		var renderState renderState
		for {
			select {
			case <-time.After(50 * time.Millisecond):
				ag.render(true, &renderState)
			case _, open := <-ag.wake:
				ag.render(false, &renderState)
				if !open {
					return
				}
			}
		}
	}()
}

// stop finishes running the goroutine that updates the activity group state.
func (ag *ActivityGroup) stop() {
	ag.mu.Lock()
	started := ag.started
	stopped := ag.stopped
	ag.stopped = true
	ag.mu.Unlock()

	// Only Fancy activity groups run goroutines.
	if ag.cfg.Fancy && started && !stopped {
		close(ag.wake)
		<-ag.done
	}
}

// addActivity adds a new activity to the list of activities.
func (ag *ActivityGroup) addActivity(a *Activity) {
	ag.mu.Lock()
	defer ag.mu.Unlock()
	if !ag.stopped {
		ag.active = append(ag.active, a)
		ag.wakeUpLocked()
	}
}

// updateActivity calls the callback under the lock if the activity group is
// still running.
//
// Returns true if the callback was called.
func (ag *ActivityGroup) updateActivity(cb func()) bool {
	ag.mu.Lock()
	defer ag.mu.Unlock()
	if !ag.stopped {
		cb()
		ag.wakeUpLocked()
	}
	return !ag.stopped
}

// wakeUpLocked wakes up internal rendering goroutine.
//
// Called under the lock, with ag.stopped set to false.
func (ag *ActivityGroup) wakeUpLocked() {
	ag.ensureRunningLocked()
	if ag.cfg.Fancy {
		select {
		case ag.wake <- struct{}{}:
		default:
		}
	}
}

// render spins the spinners and rewrites the terminal.
func (ag *ActivityGroup) render(advance bool, rs *renderState) {
	// Throttle how often terminal.GetSize is called since it's not clear how
	// heavy it is (but it is clear that the terminal's width doesn't change
	// often).
	if rs.termCheck.IsZero() || time.Since(rs.termCheck) > time.Second {
		rs.termCheck = time.Now()
		rs.termWidth, _, _ = term.GetSize(int(ag.cfg.Term.Fd()))
		if rs.termWidth == 0 {
			rs.termWidth = 100
		}
	}

	// Get the snapshot of the new UI state to render.
	lines, activeNum := ag.refresh(advance, rs.termWidth)

	// Move the cursor up to start overwriting previously written lines.
	if rs.linesToRedraw > 0 {
		_, _ = fmt.Fprintf(ag.cfg.Term, "\033[%dA", rs.linesToRedraw)
	}
	// Render all lines, overwriting what was there previously.
	for _, line := range lines {
		_, _ = fmt.Fprintf(ag.cfg.Term, "\r\033[K%s\n", line)
	}

	// Tell the next render(...) call how many lines it should overwrite. We won't
	// be overwritting inactive lines anymore.
	rs.linesToRedraw = activeNum
}

// refresh asks activities to update their spinners and render themselves.
func (ag *ActivityGroup) refresh(advance bool, termWidth int) (lines []string, activeNum int) {
	ag.mu.Lock()
	defer ag.mu.Unlock()

	// Move all finished activities to the top. This rendering pass is the last
	// pass where we write their status. After that they'll just stay static in
	// the terminal history forever as finished.
	sort.SliceStable(ag.active, func(i, j int) bool {
		return ag.active[i].done && !ag.active[j].done
	})

	// Render all activities (active and no longer active).
	lines = make([]string, len(ag.active))
	for i, a := range ag.active {
		lines[i] = renderToLine(a, advance, termWidth)
	}

	// Keep tracking only active activities.
	active := ag.active[:0]
	for _, a := range ag.active {
		if !a.done {
			active = append(active, a)
		}
	}
	ag.active = active

	return lines, len(active)
}

var spinnerChars = []rune("⣾⣽⣻⢿⡿⣟⣯⣷")

// renderToLine is called from the inner rendering goroutine under the activity
// group lock.
//
// It returns a single line representing this activity in the UI.
func renderToLine(a *Activity, advance bool, termWidth int) string {
	if !a.done && advance {
		a.spinner++
	}

	var buf strings.Builder

	// Keep track of how many runes we still can fit into the line. Note that we
	// can't just use buf.Len() to calculate it since it returns number of bytes,
	// not runes.
	spaceLeft := termWidth

	// Writes an "indivisible" string. It will either will all fit or all will be
	// cut if the line is too long.
	writeSymbols := func(s ...rune) {
		if len(s) < spaceLeft {
			buf.WriteString(string(s))
			spaceLeft -= len(s)
		}
	}

	// Writes a string that can be shortened if the line is too long.
	writeString := func(s string) {
		runes := utf8.RuneCountInString(s)
		if runes > spaceLeft {
			truncated := make([]rune, 0, spaceLeft)
			for _, r := range s {
				truncated = append(truncated, r)
				if spaceLeft--; spaceLeft == 1 { // leave room for '…'
					break
				}
			}
			buf.WriteString(string(append(truncated, '…')))
			spaceLeft = 0
		} else {
			buf.WriteString(s)
			spaceLeft -= runes
		}
	}

	var sym rune
	if !a.done {
		sym = spinnerChars[a.spinner%len(spinnerChars)]
	} else {
		if a.logLevel <= logging.Info {
			sym = '•' // indicates success
		} else {
			sym = '!' // indicates something is wrong
		}
	}

	// The line layout is:
	// <spinner> <subject> : <operation> : <logMessage>
	writeSymbols(' ', sym, ' ')
	writeString(a.subject)
	writeSymbols(' ', ':', ' ')
	writeString(a.operation)
	writeSymbols(' ', ':', ' ')
	writeString(a.logMessage)
	return buf.String()
}
