// Copyright 2024 The LUCI Authors.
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

// Package artifactexporter handles uploading artifacts to BigQuery.
// This is the replacement of the legacy artifact exporter in bqexp
package artifactexporter

import (
	"context"
	"sync"

	"go.chromium.org/luci/common/logging"
)

// bigArtifactState record the downloading and exporting of big artifacts.
// Big artifacts are artifacts that cannot be batch downloaded and
// may require more than 1 BigQuery row (shard).
// This leads to some situation where some shards got export, and the
// rest failed.
// This is mainly used in checkpoint, so if the task got rerun,
// we don't need to re-export the ones that have successfully exported.
type bigArtifactState struct {
	// Whether we have finished downloading the artifact.
	finishedDownloading bool

	// The number of shards that needs to be exported.
	// Only finalized when finishedDownloading == true.
	// Note: This may be different from the number of shards the artifact has.
	// It's because the previous task run may already exported some shards.
	// This is only capture the artifacts that needs to be exported in this task execution.
	numShards int

	// The number of shards that this task execution has exported.
	// Smaller than or equal to numShards.
	numShardsExported int
}

type bigArtifactStateHolder struct {
	// Mapping between an artifact uniquifier and its state
	States map[string]*bigArtifactState
	mu     sync.Mutex
}

func NewBigArtifactStateHolder() *bigArtifactStateHolder {
	return &bigArtifactStateHolder{
		States: map[string]*bigArtifactState{},
	}
}

func (sh *bigArtifactStateHolder) finishDownloading(ctx context.Context, uniquifier string) {
	sh.mu.Lock()
	if state, ok := sh.States[uniquifier]; ok {
		state.finishedDownloading = true
	} else {
		logging.Errorf(ctx, "bigArtifactStateHolder has no uniquifier %s", uniquifier)
	}
	sh.mu.Unlock()
}

func (sh *bigArtifactStateHolder) increaseNumShards(uniquifier string) {
	sh.mu.Lock()
	if state, ok := sh.States[uniquifier]; ok {
		state.numShards++
	}
	sh.mu.Unlock()
}

func (sh *bigArtifactStateHolder) increaseNumShardsExported(uniquifier string) {
	sh.mu.Lock()
	if state, ok := sh.States[uniquifier]; ok {
		state.numShardsExported++
	}
	sh.mu.Unlock()
}

func (sh *bigArtifactStateHolder) create(uniquifier string) {
	sh.States[uniquifier] = &bigArtifactState{}
}

func (sh *bigArtifactStateHolder) exist(uniquifier string) bool {
	_, ok := sh.States[uniquifier]
	return ok
}

func (sh *bigArtifactStateHolder) finishedDownloading(uniquifier string) bool {
	if state, ok := sh.States[uniquifier]; ok {
		return state.finishedDownloading
	}
	return false
}

func (sh *bigArtifactStateHolder) finishedExporting(uniquifier string) bool {
	if state, ok := sh.States[uniquifier]; ok {
		return state.finishedDownloading && state.numShards == state.numShardsExported
	}
	return false
}
