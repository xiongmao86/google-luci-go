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
	"reflect"

	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/logging"
)

// StepView is a window into the build State.
//
// You can obtain/manipulate this with the Step.Modify method.
type StepView struct {
	SummaryMarkdown string
	Tags            []*pb.StringPair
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
		tags := []*pb.StringPair{}
		for _, pair := range s.stepPb.Tags {
			tags = append(tags, &pb.StringPair{
				Key:   pair.Key,
				Value: pair.Value,
			})
		}

		oldView := StepView{s.stepPb.SummaryMarkdown, s.stepPb.Tags}
		newView := oldView // shallow copy
		cb(&newView)
		if oldView.SummaryMarkdown != newView.SummaryMarkdown {
			logSM = newView.SummaryMarkdown
			s.stepPb.SummaryMarkdown = newView.SummaryMarkdown
			return true
		}
		// Comparing if the array of tags are equal or not
		if !reflect.DeepEqual(tags, newView.Tags) {
			logTags = newView.Tags
			s.stepPb.Tags = newView.Tags
			return true
		}
		return false
	})
	if s.logsink() == nil && len(logSM) > 0 {
		logging.Debugf(s.ctx, "changed SummaryMarkdown: %s", logSM)
	}
	if s.logsink() == nil && len(logTags) > 0 {
		logging.Debugf(s.ctx, "changed Tags: %s", logTags)
	}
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
		m := s.stepPb.Tags
		m = append(m, &pb.StringPair{
			Key:   key,
			Value: value,
		})
		s.Modify(func(v *StepView) {
			v.Tags = m
		})
	}
}
