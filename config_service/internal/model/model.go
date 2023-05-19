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

// Package model package model contains Datastore models Config Service uses.
package model

import (
	"time"

	"cloud.google.com/go/datastore"

	cfgcommonpb "go.chromium.org/luci/common/proto/config"
)

const (
	// ConfigSetKind is the Datastore entity kind for ConfigSet.
	ConfigSetKind = "ConfigSetV2"

	// RevisionKind is the Datastore entity kind for Revision.
	RevisionKind = "RevisionV2"

	// FileKind is the Datastore entity kind for File.
	FileKind = "FileV2"

	// ImportAttemptKind is the Datastore entity kind for ImportAttempt.
	ImportAttemptKind = "ImportAttemptV2"

	// CurrentConfigSetVersion can be updated to force a global refresh for the
	// ConfigSet and its child entities.
	CurrentConfigSetVersion = 0
)

// ConfigSet is a versioned collection of config files.
type ConfigSet struct {
	_kind string `gae:"$kind,ConfigSetV2"`

	// ID is the name of a config set.
	// Examples: services/luci-config, projects/chromium.
	ID string `gae:"$id"`

	// Latest revision info for this config set.
	LatestRevision RevisionInfo `gae:"latest_revision,noindex"`
	// The source location which points the root of this config set.
	Location string `gae:"location"`
	// The global version of the config set.
	version int64 `gae:"version"`
}

// Revision is a single revision of a config set. Immutable.
type Revision struct {
	_kind string `gae:"$kind,RevisionV2"`

	// ID is a revision name. If imported from Git, it is a commit hash.
	ID string `gae:"$id"`
	// ConfigSet is a key for parent ConfigSet.
	ConfigSet *datastore.Key `gae:"$parent"`
}

// File represents a single config file. Immutable
type File struct {
	_kind string `gae:"$kind,FileV2"`

	//  ID is the filename.
	ID string `gae:"$id"`
	// Revision is a key for parent Revision.
	Revision *datastore.Key `gae:"$parent"`
	// The timestamp of this File entity is imported.
	CreateTime time.Time `gae:"create_time"`
	// Raw content of the small config file.
	Content []byte `gae:"content"`
	// The Google Cloud Storage URI where the large file stores.
	// The format is "gs://<bucket>/<object_name>"
	// Note: Either Content field or GcsUri field will be set, but not both.
	GcsURI string `gae:"gcs_uri,noindex"`
	// SHA256 hash of the file content.
	ContentHash string `gae:"content_hash"`
	// A pinned, fully resolved URL to this file (e.g. a Gitiles URL).
	URL string `gae:"url"`
}

// ImportAttempt describes what happened last time we tried to import a config
// set.
type ImportAttempt struct {
	_kind string `gae:"$kind,ImportAttemptV2"`

	// ID is always the string "last" because we only need last attempt info.
	ID string `gae:"$id,last"`

	// ConfigSet is a key for parent ConfigSet.
	ConfigSet *datastore.Key `gae:"$parent"`
	// Refer to the revision info.
	Revision RevisionInfo `gae:"revision,noindex"`
	// Whether this attemp is succeeded.
	Success bool `gae:"success,noindex"`
	// A human-readable message about this import attempt.
	Message string `gae:"message,noindex"`
	// The validation error message return by the corresponding downstream
	// application when calling its validation API.
	ValidationMessage *cfgcommonpb.ValidationResponseMessage `gae:"validationMessage, noindex"`
}

// RevisionInfo contains a revision metadata.
// Referred by ConfigSet and ImportAttempt.
type RevisionInfo struct {
	// ID is a revision name. If imported from Git, it is a commit hash.
	ID string `gae:"id"`
	// A pinned reversion url to this config set in the source repo.
	URL string `gae:"url"`
	// The commit time of this revision.
	Time time.Time `gae:"time"`
	// The committer's email
	CommitterEmail string `gae:"committer_email"`
}
