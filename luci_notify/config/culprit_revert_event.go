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

package config

import (
	"time"
)

// CulpritRevertEvent represents an automated revert that should trigger
// tree reopening if all failing builds started before this revert landed.
//
// This entity is created by LUCI Bisection when it reverts a culprit CL
// and is consumed by the tree status update cron job to determine if
// the tree should be automatically reopened.
type CulpritRevertEvent struct {
	// TreeName is the tree that should be considered for reopening.
	// This is the entity ID.
	TreeName string `gae:"$id"`

	// RevertLandTime is when the automated revert landed.
	// Used to compare against TreeCloser.BuildCreateTime.
	// If all failing builds started before this time, the revert
	// should fix them all and we can reopen the tree.
	RevertLandTime time.Time

	// CulpritReviewURL is the URL of the culprit CL that was reverted.
	// Used for generating the tree status message.
	CulpritReviewURL string

	// RevertReviewURL is the URL of the revert CL that landed.
	// Used for generating the tree status message.
	RevertReviewURL string

	// CreatedAt is when this event was created.
	// Used for cleanup of old events (TTL-like behavior).
	CreatedAt time.Time

	// Processed indicates whether updateTree has already considered this event.
	// Set to true after the first updateTree run that uses it to reopen the tree
	// (or determines it cannot help). This prevents the same event from being
	// processed multiple times across different cron runs, and provides an audit
	// trail for debugging.
	Processed bool
}
