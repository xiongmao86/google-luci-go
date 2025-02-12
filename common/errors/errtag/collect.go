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

package errtag

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

var knownTags = []TagType{}
var knownTagsMu sync.RWMutex

func getKnownTags() []TagType {
	knownTagsMu.RLock()
	defer knownTagsMu.RUnlock()
	return slices.Clone(knownTags)
}

// CollectedValues maps Tag description to one or more values for an error,
// obtained via [Collect].
type CollectedValues map[string]any

func (c CollectedValues) String() string {
	bld := strings.Builder{}
	for _, k := range slices.Sorted(maps.Keys(c)) {
		fmt.Fprintf(&bld, "%s: %#v\n", k, c[k])
	}
	// TrimSpace to remove trailing \n
	return strings.TrimSpace(bld.String())
}

// Collect scans the error for all known tag keys and returns a map of tag
// description to the current value for that tag.
func Collect(err error, exclude ...TagType) CollectedValues {
	var excludedKeys map[*string]bool
	if len(exclude) > 0 {
		excludedKeys = make(map[*string]bool, len(exclude))
		for _, ek := range exclude {
			excludedKeys[ek.getKey()] = true
		}
	}

	var ret CollectedValues

	for _, tag := range getKnownTags() {
		key := tag.getKey()
		if excludedKeys[key] {
			continue
		}
		found := tag.findExistingIface(err)
		if found != nil {
			if ret == nil {
				ret = CollectedValues{}
			}
			ret[*key] = found
		}
	}

	return ret
}
