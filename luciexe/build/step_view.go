// Copyright 2020 The LUCI Authors.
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

package build

import (
	"sort"

	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/data/sortby"
	"go.chromium.org/luci/common/logging"
)

// StepView is a window into the build State.
//
// You can obtain/manipulate this with the Step.Modify method.
type StepView struct {
	SummaryMarkdown string
	Tags            map[string][]string
}

// Start will change the status of this Step from SCHEDULED to STARTED and
// initializes StartTime.
//
// This must only be called for ScheduleStep invocations. If the step is already
// started (e.g. it was produced via StartStep() or Start() was already called),
// this does nothing.
func (s *Step) Start() {
	s.mutate(nil)
}

// Modify allows you to atomically manipulate the StepView for this Step.
//
// Blocking in Modify will block other callers of Modify and Set*, as well as
// the ability for the build State to be sent (with the function set by
// OptSend).
//
// The Set* methods should be preferred unless you need to read/modify/write
// View items.
//
// This starts the step if it's still SCHEDULED.
func (s *Step) Modify(cb func(*StepView)) {
	logSM := ""
	logTags := []*pb.StringPair{}
	s.mutate(func() bool {
		// Creating a deep copy of tags
		// note: we keep pb.Tags sorted at all times
		tags := convertPbTagsToMap(s.stepPb.Tags)
		view := StepView{s.stepPb.SummaryMarkdown, tags}
		cb(&view)

		// callback w/ tags
		tagOut := make([]*pb.StringPair, 0, len(view.Tags))
		for key, vals := range view.Tags {
			for _, val := range vals {
				tagOut = append(tagOut, &pb.StringPair{Key: key, Value: val})
			}
		}
		sort.Slice(tagOut, sortby.Chain{
			func(i, j int) bool { return tagOut[i].Key < tagOut[j].Key },
			func(i, j int) bool { return tagOut[i].Value < tagOut[j].Value },
		}.Use)

		sumMkdMod, tagsMod := wasModified(s.stepPb.SummaryMarkdown, s.stepPb.Tags, &view)

		if sumMkdMod {
			logSM = view.SummaryMarkdown
			s.stepPb.SummaryMarkdown = view.SummaryMarkdown
		}
		if tagsMod {
			// TODO: @randymaldonado change this to a diff between
			// tagOut and s.stepPb.Tags.
			logTags = tagOut
			s.stepPb.Tags = tagOut
		}
		if sumMkdMod || tagsMod {
			return true
		}
		return false
	})
	if s.logsink() == nil {
		if len(logSM) > 0 {
			logging.Debugf(s.ctx, "changed SummaryMarkdown: %s", logSM)
		}
		if len(logTags) > 0 {
			logging.Debugf(s.ctx, "changed Tags: %s", logTags)
		}
	}
}

func convertPbTagsToMap(tags []*pb.StringPair) map[string][]string {
	tagsMap := make(map[string][]string, len(tags))
	for _, pair := range tags {
		tagsMap[pair.Key] = append(tagsMap[pair.Key], pair.Value)
	}
	return tagsMap
}

func wasModified(oldSummaryMarkdown string, tagsPb []*pb.StringPair, view *StepView) (sumMkdMod bool, tagsMod bool) {
	summaryMarkdownModified := false
	tagsModified := false
	if oldSummaryMarkdown != view.SummaryMarkdown {
		summaryMarkdownModified = true
	}
	tags := convertPbTagsToMap(tagsPb)
	if len(tags) != len(view.Tags) {
		tagsModified = true
		return summaryMarkdownModified, tagsModified
	}
	for key, vals := range view.Tags {
		if len(vals) != len(tags[key]) {
			tagsModified = true
			break
		}
	}
	return summaryMarkdownModified, tagsModified
}

// SetSummaryMarkdown atomically sets the step's SummaryMarkdown field.
func (s *Step) SetSummaryMarkdown(summaryMarkdown string) {
	s.Modify(func(v *StepView) {
		v.SummaryMarkdown = summaryMarkdown
	})
}

// SetTags sets the step's tag field by appending the new tag to the existing list.
func (s *Step) SetTags(key, value string) {
	if key != "" && value != "" {
		tags := convertPbTagsToMap(s.stepPb.Tags)
		tags[key] = append(tags[key], value)
		s.Modify(func(v *StepView) {
			v.Tags = tags
		})
	}
}
