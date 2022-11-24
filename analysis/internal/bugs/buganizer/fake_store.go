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

package buganizer

import (
	"fmt"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/third_party/google.golang.org/genproto/googleapis/devtools/issuetracker/v1"
)

// issueData represents all data that the store keeps for an issue.
type IssueData struct {
	// The issue itself.
	Issue *issuetracker.Issue
	// All comments for the issue.
	Comments []*issuetracker.IssueComment
	// The updates on the issue.
	IssueUpdates []*issuetracker.IssueUpdate
	// The list of issue relationships this issue has.
	// Use this field to set source and destination relationsships
	// of duplicate issues.
	IssueRelationships []*issuetracker.IssueRelationship
	// Determines whether the issue should fail update requests.
	// Use this flag to validate behaviours of failed updates.
	ShouldFailUpdates bool
}

// fakeIssueStore is an in-memory store for issues.
// The store doesn't generate the corresponding
// IssueUpdate for an issue update.
type FakeIssueStore struct {
	issues map[int64]*IssueData
	ids    int64
}

// Creates a new in-memory fake issue store.
func NewFakeIssueStore() *FakeIssueStore {
	return &FakeIssueStore{
		issues: make(map[int64]*IssueData),
	}
}

// StoreIssue stores an issue in the in-memory store.
func (fis *FakeIssueStore) StoreIssue(issue *issuetracker.Issue) *issuetracker.Issue {
	_, ok := fis.issues[issue.IssueId]
	if ok {
		return issue
	} else {
		fis.ids += 1
		issue.IssueId = fis.ids
		fis.issues[issue.IssueId] = &IssueData{
			Issue:        issue,
			Comments:     make([]*issuetracker.IssueComment, 0),
			IssueUpdates: make([]*issuetracker.IssueUpdate, 0),
		}
		return issue
	}
}

func (fis *FakeIssueStore) BatchGetIssues(issueIds []int64) ([]*issuetracker.Issue, error) {
	issues := make([]*issuetracker.Issue, len(issueIds))
	for _, id := range issueIds {
		issueData, ok := fis.issues[id]
		if !ok {
			return nil, errors.New(fmt.Sprintf("Issue does not exist: %d", id))
		}
		issues = append(issues, issueData.Issue)
	}
	return issues, nil
}

func (fis *FakeIssueStore) GetIssue(id int64) (*IssueData, error) {
	issueData, ok := fis.issues[id]
	if !ok {
		return nil, errors.New(fmt.Sprintf("Issue does not exist: %d", id))
	}
	return issueData, nil
}

func (fis *FakeIssueStore) ListIssueUpdates(id int64) ([]*issuetracker.IssueUpdate, error) {
	issueData, ok := fis.issues[id]
	if !ok {
		return nil, errors.New(fmt.Sprintf("Issue does not exist: %d", id))
	}
	return issueData.IssueUpdates, nil
}
