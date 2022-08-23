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

package quota

import (
	"sync"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
)

type Application struct {
	id        string
	resources map[string]bool
}

var quotaApplicationsMu sync.RWMutex
var quotaApplications = map[string]*Application{}
var quotaApplicationsClosed bool
var quotaAppTypesOnce sync.Once
var quotaAppTypes map[string]stringset.Set

type ApplicationOptions struct {
	// ResourceTypes enumerates all the ResourceTypes this application can use.
	//
	// If mapped to `true`, users with the `quota.accounts.write` realm permission
	// will be able to manipulate accounts of this ResourceType within that realm.
	//
	// Note that users with `quota.accounts.write` in the
	// `@internal:<service deployment>` realm have write access to all quota
	// accounts.
	//
	// All users with read access (project realm or @internal) will still be able
	// to observe these accounts.
	ResourceTypes map[string]bool
}

func (ao ApplicationOptions) Register(appID string) *Application {
	quotaApplicationsMu.Lock()
	defer quotaApplicationsMu.Unlock()

	if quotaApplicationsClosed {
		panic(errors.New("quota app registration alredy closed"))
	}
	if _, ok := quotaApplications[appID]; ok {
		panic(errors.Reason("appID %q already registered", appID).Err())
	}
	if len(ao.ResourceTypes) == 0 {
		panic(errors.New("quota app registration requires at least one resource type"))
	}
	resources := make(map[string]bool, len(ao.ResourceTypes))
	for k, v := range ao.ResourceTypes {
		resources[k] = v
	}
	ret := &Application{appID, resources}
	quotaApplications[appID] = ret
	return ret
}

func getRegisteredAppsTypes() map[string]stringset.Set {
	quotaAppTypesOnce.Do(func() {
		quotaApplicationsMu.Lock()
		defer quotaApplicationsMu.Unlock()
		quotaApplicationsClosed = true

		quotaAppTypes = make(map[string]stringset.Set, len(quotaApplications))
		for app, opts := range quotaApplications {
			set := stringset.New(len(opts.resources))
			for k := range opts.resources {
				set.Add(k)
			}
			quotaAppTypes[app] = set
		}
	})
	return quotaAppTypes
}
