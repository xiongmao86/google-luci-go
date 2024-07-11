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

package artifactexporter

import (
	"context"
	"sync"

	"go.chromium.org/luci/common/logging"
)

// artifactState record the downloading and exporting of  artifacts.
// Some artifacts are big and may require more than 1 BigQuery row (shard).
// This leads to some situation where some shards got export, and the
// rest failed.
// This state will captures whether an artifact has been fully downloaded
// and exported to BigQuery.
// This is mainly used in checkpoint, so if the task got rerun,
// we don't need to re-export the ones that have successfully exported.
type artifactState struct {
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

type artifactStateHolder struct {
	// Mapping between an artifact uniquifier and its state
	States map[string]*artifactState
	mu     sync.Mutex
}

func NewArtifactStateHolder() *artifactStateHolder {
	return &artifactStateHolder{
		States: map[string]*artifactState{},
	}
}

func (sh *artifactStateHolder) finishDownloading(ctx context.Context, uniquifier string) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if state, ok := sh.States[uniquifier]; ok {
		state.finishedDownloading = true
	} else {
		logging.Errorf(ctx, "bigArtifactStateHolder has no uniquifier %s", uniquifier)
	}
}

func (sh *artifactStateHolder) increaseNumShards(uniquifier string) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if state, ok := sh.States[uniquifier]; ok {
		state.numShards++
	}
}

func (sh *artifactStateHolder) increaseNumShardsExported(uniquifier string) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if state, ok := sh.States[uniquifier]; ok {
		state.numShardsExported++
	}
}

func (sh *artifactStateHolder) create(uniquifier string) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	sh.States[uniquifier] = &artifactState{}
}

func (sh *artifactStateHolder) exist(uniquifier string) bool {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	_, ok := sh.States[uniquifier]
	return ok
}

func (sh *artifactStateHolder) finishedExporting(uniquifier string) bool {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if state, ok := sh.States[uniquifier]; ok {
		return state.finishedDownloading && state.numShards == state.numShardsExported
	}
	return false
}
