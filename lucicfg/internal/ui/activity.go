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
)

// Activity represents some process that emits some logging.
//
// There can be multiple activities running at the same time. Their logging will
// be displayed in a coordinated way via an ActivityGroup.
//
// Once installed into a context via NewActivity it also acts as a logger sink
// in that context.
type Activity struct {
	// TODO
}

// ActivityInfo is description of the activity.
type ActivityInfo struct {
	Package string // the package being worked on
	Version string // the version being worked on (or "" if not important)
}

// NewActivity creates a new activity and registers it in the current activity
// group.
//
// All logging through the context will be attributed to this activity.
//
// Does nothing (and returns a noop *Activity) if the context doesn't have
// an ActivityGroup set.
func NewActivity(ctx context.Context, info ActivityInfo) *Activity {
	// TODO
	return &Activity{}
}

// SetCurrentActivity sets the given activity as current in the context.
//
// All logging through the context will be attributed to this activity.
func SetCurrentActivity(ctx context.Context, a *Activity) context.Context {
	// TODO
	return ctx
}

// Done finalizes the activity.
func (a *Activity) Done(err error) {
	// TODO
}
