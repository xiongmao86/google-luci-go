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

// Package testfailuredetection analyses recent test failures with
// the changepoint analysis from LUCI analysis, and select test failures to bisect.
package testfailuredetection

import (
	"sort"

	"go.chromium.org/luci/bisection/model"
)

func First(groups []*sortableTestFailureGroup) *sortableTestFailureGroup {
	Sort(groups)
	return groups[0]
}

// Sort sorts slice of CLs by their CLID.
func Sort(groups []*sortableTestFailureGroup) {
	sort.Sort(sortableTestFailureGroups(groups))
}

type sortableTestFailureGroup struct {
	testFailures          []*model.TestFailure
	redundancyScore       float64
	regressionEndPosition int64
}

type sortableTestFailureGroups []*sortableTestFailureGroup

// Len is the number of elements in the collection.
func (s sortableTestFailureGroups) Len() int {
	return len(s)
}

// Less reports whether the element with
// index i should sort before the element with index j.
func (s sortableTestFailureGroups) Less(i int, j int) bool {
	if s[i].redundancyScore != s[j].redundancyScore {
		return s[i].redundancyScore < s[j].redundancyScore
	}
	return s[i].regressionEndPosition > s[j].regressionEndPosition
}

// Swap swaps the elements with indexes i and j.
func (s sortableTestFailureGroups) Swap(i int, j int) {
	s[i], s[j] = s[j], s[i]
}
