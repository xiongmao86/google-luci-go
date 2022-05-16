// Copyright 2022 The LUCI Authors.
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

package bbfake

import (
	"encoding/json"
	"fmt"
	"sync"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/cv/internal/buildbucket"
)

type fakeHost struct {
	buildStoreMu  sync.RWMutex
	buildStore    map[int64]*bbpb.Build // build ID -> build
	configStoreMu sync.RWMutex
	configStore   map[string]*bbpb.BuildbucketCfg // project name -> config
}
type Fake struct {
	hostsMu sync.Mutex
	hosts   map[string]*fakeHost // host name -> fakeHost
}

func (f *Fake) NewClientFactory() buildbucket.ClientFactory {
	return clientFactory{
		fake: f,
	}
}

// AddBuilder adds a new builder configuration to fake Buildbucket host.
//
// Overwrites the existing builder if the same builder already exists.
// `properties` should be marshallable by `encoding/json`.
func (f *Fake) AddBuilder(host string, builder *bbpb.BuilderID, properties interface{}) *Fake {
	fh := f.ensureHost(host)
	fh.configStoreMu.Lock()
	defer fh.configStoreMu.Unlock()
	if _, ok := fh.configStore[builder.GetProject()]; !ok {
		fh.configStore[builder.GetProject()] = &bbpb.BuildbucketCfg{}
	}
	cfg := fh.configStore[builder.GetProject()]
	var bucket *bbpb.Bucket
	for _, b := range cfg.GetBuckets() {
		if b.Name == builder.GetBucket() {
			bucket = b
			break
		}
	}
	if bucket == nil {
		bucket = &bbpb.Bucket{Swarming: &bbpb.Swarming{}}
		cfg.Buckets = append(cfg.GetBuckets(), bucket)
	}
	bProperties, err := json.Marshal(properties)
	if err != nil {
		panic(err)
	}
	builderCfg := &bbpb.BuilderConfig{
		Name:       builder.GetBuilder(),
		Properties: string(bProperties),
	}
	for i, b := range bucket.GetSwarming().GetBuilders() {
		if b.Name == builder.Builder {
			bucket.GetSwarming().GetBuilders()[i] = builderCfg
			return f
		}
	}
	bucket.GetSwarming().Builders = append(bucket.GetSwarming().GetBuilders(), builderCfg)
	return f
}

// AddBuild adds a build to fake Buildbucket host.
//
// Reads Buildbucket hostname from `infra.buildbucket.hostname`.
// Overwrites the existing build if the build with same ID already exists.
func (f *Fake) AddBuild(build *bbpb.Build) {
	host := build.GetInfra().GetBuildbucket().GetHostname()
	if host == "" {
		panic(fmt.Errorf("missing host for build %d", build.Id))
	}
	fh := f.ensureHost(host)
	fh.buildStoreMu.Lock()
	fh.buildStore[build.GetId()] = build
	fh.buildStoreMu.Unlock()
}

func (f *Fake) ensureHost(host string) *fakeHost {
	f.hostsMu.Lock()
	defer f.hostsMu.Unlock()
	if _, ok := f.hosts[host]; !ok {
		if f.hosts == nil {
			f.hosts = make(map[string]*fakeHost)
		}
		f.hosts[host] = &fakeHost{
			buildStore:  make(map[int64]*bbpb.Build),
			configStore: make(map[string]*bbpb.BuildbucketCfg),
		}
	}
	return f.hosts[host]
}

func (fh *fakeHost) getBuild(id int64) *bbpb.Build {
	fh.buildStoreMu.RLock()
	defer fh.buildStoreMu.RUnlock()
	if build, ok := fh.buildStore[id]; ok {
		return proto.Clone(build).(*bbpb.Build)
	}
	return nil
}

func (fh *fakeHost) updateBuild(id int64, cb func(*bbpb.Build)) *bbpb.Build {
	fh.buildStoreMu.Lock()
	defer fh.buildStoreMu.Unlock()
	if build, ok := fh.buildStore[id]; ok {
		cb(build)
		// store a copy to avoid cb keeps the reference to the build and mutate it
		// later.
		fh.buildStore[id] = proto.Clone(build).(*bbpb.Build)
		return build
	}
	return nil
}

func (fh *fakeHost) iterBuildStore(cb func(*bbpb.Build)) {
	fh.buildStoreMu.RLock()
	defer fh.buildStoreMu.RUnlock()
	for _, build := range fh.buildStore {
		cb(proto.Clone(build).(*bbpb.Build))
	}
}
