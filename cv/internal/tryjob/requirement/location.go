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

package requirement

import (
	"context"
	"fmt"
	"regexp"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/run"
)

// locationFilterMatch returns true if a builder is included, given
// the location filters and CLs (and their file paths).
//
// Returns true if a builder is included (i.e. should be triggered) and false
// otherwise. Panics if a regex is invalid.
func locationFilterMatch(ctx context.Context, locationFilters []*cfgpb.Verifiers_Tryjob_Builder_LocationFilter, cls []*run.RunCL) (bool, error) {
	if len(locationFilters) == 0 {
		// If there are no location filters, the builder is included.
		return true, nil
	}

	// For efficiency, pre-compile all regexes here. This also checks whether
	// the regexes are valid.
	compiled, err := compileLocationFilters(ctx, locationFilters)
	if err != nil {
		return true, err
	}

	for _, cl := range cls {
		gerrit := cl.Detail.GetGerrit()
		host := gerrit.GetHost()
		project := gerrit.GetInfo().GetProject()

		// If the first filter is an exclude filter, then include by default, and
		// vice versa.
		included := locationFilters[0].Exclude

		// Gerrit treats CLs representing merged commits (i.e. CLs with with a
		// git commit with multiple parents) as having no file diff. In this
		// case, the builder is included. See crbug/1006534.
		if len(gerrit.GetFiles()) == 0 {
			return true, nil
		}

		for _, path := range gerrit.GetFiles() {
			// Whether the file is included is determined by the last filter to match.
			// So we can iterate through the filters backwards and break when we have
			// a match.
			for i := len(compiled) - 1; i >= 0; i-- {
				f := compiled[i]
				hostMatch := f.hostRE == nil || f.hostRE.MatchString(host)
				if !hostMatch {
					continue
				}
				projectMatch := f.projectRE == nil || f.projectRE.MatchString(project)
				if !projectMatch {
					continue
				}
				pathMatch := f.pathRE == nil || f.pathRE.MatchString(path)
				// Check for inclusion.
				if pathMatch {
					// If it's a match, then this is the filter that applies. Break.
					included = !f.exclude
					break
				}
			}
		}
		// If at least one file in one CL is included, then the builder is included.
		if included {
			return true, nil
		}
	}

	// After looping through all files in all CLs, all were considered excluded.
	return false, nil
}

// compileLocationFilters precompiles regexes in a LocationFilter.
//
// Returns an error if a regex is invalid.
func compileLocationFilters(ctx context.Context, locationFilters []*cfgpb.Verifiers_Tryjob_Builder_LocationFilter) ([]compiledLocationFilter, error) {
	ret := make([]compiledLocationFilter, len(locationFilters))
	for i, lf := range locationFilters {
		var err error
		if lf.GerritHostRegexp != "" {
			ret[i].hostRE, err = regexp.Compile(fmt.Sprintf("^%s$", lf.GerritHostRegexp))
			if err != nil {
				return nil, err
			}
		}
		if lf.GerritProjectRegexp != "" {
			ret[i].projectRE, err = regexp.Compile(fmt.Sprintf("^%s$", lf.GerritProjectRegexp))
			if err != nil {
				return nil, err
			}
		}
		if lf.PathRegexp != "" {
			ret[i].pathRE, err = regexp.Compile(fmt.Sprintf("^%s$", lf.PathRegexp))
			if err != nil {
				return nil, err
			}
		}
		ret[i].exclude = lf.Exclude
	}
	return ret, nil
}

// compiledLocationFilter stores the same information as the LocationFilter
// message in the config proto, but with compiled regexes.
type compiledLocationFilter struct {
	// Compiled regexes; nil if the regex is nil in the LocationFilter.
	hostRE    *regexp.Regexp
	projectRE *regexp.Regexp
	pathRE    *regexp.Regexp
	// Whether this filter is an exclude filter.
	exclude bool
}
