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
	"cmp"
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
type CollectedValues map[TagKey]any

// String renders the CollectedValues to a multi-line string.
//
// NOTE: If multiple TagKey's were created with the same description text, it is
// possible to see the same descriptive string on the left hand side multiple
// times. This probably indicates that there is a bug in the program (possibly
// due to copy/pasting a [MakeTag] invocation, or using MakeTag in a way where the
// output is not correctly reused across the process).
func (c CollectedValues) String() string {
	bld := strings.Builder{}
	keys := slices.Collect(maps.Keys(c))
	slices.SortFunc(keys, func(a, b TagKey) int {
		return cmp.Compare(*a.unique, *b.unique)
	})
	for _, k := range keys {
		fmt.Fprintf(&bld, "%s: %#v\n", k, c[k])
	}
	// TrimSpace to remove trailing \n
	return strings.TrimSpace(bld.String())
}

// Collect scans the error for all known tag keys and returns a map of tag
// description to the current value for that tag.
func Collect(err error, exclude ...TagType) CollectedValues {
	var excludedKeys map[TagKey]bool
	if len(exclude) > 0 {
		excludedKeys = make(map[TagKey]bool, len(exclude))
		for _, ek := range exclude {
			excludedKeys[ek.Key()] = true
		}
	}

	var ret CollectedValues

	for _, tag := range getKnownTags() {
		key := tag.Key()
		if excludedKeys[key] {
			continue
		}
		found := tag.findExistingIface(err)
		if found != nil {
			if ret == nil {
				ret = CollectedValues{}
			}
			ret[key] = found
		}
	}

	return ret
}
