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
	"context"
	"strconv"

	"go.chromium.org/luci/analysis/internal/bugs"
	"go.chromium.org/luci/analysis/internal/clustering/rules"
	configpb "go.chromium.org/luci/analysis/proto/config"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/third_party/google.golang.org/genproto/googleapis/devtools/issuetracker/v1"
	"google.golang.org/protobuf/encoding/prototext"
)

// The maximum number of issues you can get from Buganizer.
// This is set by Buganizer.
const maxPageSize = 100

var textPBMultiline = prototext.MarshalOptions{
	Multiline: true,
}

type BugManager struct {
	client issuetracker.IssueTrackerClient
	// The GAE APP ID, e.g. "luci-analysis".
	appID string
	// The LUCI Project.
	project string
	// The snapshot of configuration to use for the project.
	projectCfg *configpb.ProjectConfig
	// The generator used to generate updates to Buganizer bugs.
	requestGenerator RequestGenerator

	// This flags toggles the bug manager to stub the calls to
	// Buganizer and mock the responses and behaviour of issue manipluation.
	// Use this flag for testing purposes ONLY.
	Simulate bool
}

// NewBugManager Creates a new Buganizer bug manager than can be
// used to manipulate bugs in Buganizer.
// Use the `simulate` flag to use the manager in simulation mode
// while testing.
func NewBugManager(client issuetracker.IssueTrackerClient,
	appID, project string,
	projectCfg *configpb.ProjectConfig,
	simulate bool) BugManager {
	requestGenerator := NewRequestGenerator(
		client,
		appID,
		project,
		projectCfg,
	)
	return BugManager{
		client:           client,
		projectCfg:       projectCfg,
		appID:            appID,
		project:          project,
		requestGenerator: *requestGenerator,
		Simulate:         simulate,
	}
}

// Create creates an issue in Buganzier and returns the issue ID.
func (bm *BugManager) Create(ctx context.Context, cluster *bugs.CreateRequest) (int64, error) {
	createIssueRequest := bm.requestGenerator.PrepareNew(
		cluster.Impact,
		cluster.Description,
		bm.projectCfg.BuganizerConfig.DefaultComponent.Id,
	)
	var issueId int64
	if bm.Simulate {
		logging.Debugf(ctx, "Would create Buganizer issue: %s", textPBMultiline.Format(createIssueRequest))
		return -1, nil
	} else {
		issue, err := bm.client.CreateIssue(ctx, createIssueRequest)
		if err != nil {
			return -1, errors.Annotate(err, "create Buganizer issue").Err()
		}
		issueId = issue.IssueId
	}

	issueCommentReq := bm.requestGenerator.PrepareLinkComment(issueId)
	if bm.Simulate {
		logging.Debugf(ctx, "Would update Monorail issue: %s", textPBMultiline.Format(issueCommentReq))
		return -1, bugs.ErrCreateSimulated
	}

	if _, err := bm.client.CreateIssueComment(ctx, issueCommentReq); err != nil {
		return -1, errors.Annotate(err, "create issue link comment").Err()
	}

	bugs.BugsCreatedCounter.Add(ctx, 1, bm.project, "Buganizer")
	return issueId, nil
}

// Update updates the issue in Buganizer.
func (bm *BugManager) Update(ctx context.Context, requests []bugs.BugUpdateRequest) ([]bugs.BugUpdateResponse, error) {
	issues, err := bm.fetchIssues(ctx, requests)
	if err != nil {
		return nil, errors.Annotate(err, "fetch errors for update").Err()
	}

	var responses []bugs.BugUpdateResponse

	for i, request := range requests {
		issue := issues[i]
		isDuplicate := issue.IssueState.Status == issuetracker.Issue_DUPLICATE
		shouldArchive := shouldArchiveRule(ctx, issue, request.IsManagingBug)

		if !isDuplicate && !shouldArchive && request.IsManagingBug && request.Impact != nil {
			if bm.requestGenerator.NeedsUpdate(request.Impact, issue, request.IsManagingBugPriority) {
				rule, err := rules.Read(ctx, bm.project, request.RuleID)
				if err != nil {
					return nil, errors.Annotate(err, "read impact rule").Err()
				}
				updateReq, err := bm.requestGenerator.MakeUpdate(ctx, request.Impact, issue, rule)
				if err != nil {
					return nil, errors.Annotate(err, "create update request for issue").Err()
				}
				if bm.Simulate {
					logging.Debugf(ctx, "Would update Buganizer issue: %s", textPBMultiline.Format(updateReq))
				} else {
					if _, err := bm.client.ModifyIssue(ctx, updateReq); err != nil {
						return nil, errors.Annotate(err, "failed to update Buganizer issue %s", request.Bug.ID).Err()
					}
					bugs.BugsUpdatedCounter.Add(ctx, 1, bm.project, "Buganizer")
				}
			}

			responses = append(responses, bugs.BugUpdateResponse{
				IsDuplicate:   isDuplicate,
				ShouldArchive: shouldArchive && !isDuplicate,
			})
		}
	}

	return responses, nil
}

func shouldArchiveRule(ctx context.Context, issue *issuetracker.Issue, isManaging bool) bool {
	// If the bug is set to a status like "Archived", immediately archive
	// the rule as well. We should not re-open such a bug.
	if issue.IsArchived {
		return true
	}
	now := clock.Now(ctx)
	if isManaging {
		// If LUCI Analysis is managing the bug,
		// more than 30 days since the issue was verified.
		return issue.IssueState.Status == issuetracker.Issue_VERIFIED &&
			now.Sub(issue.ModifiedTime.AsTime()).Hours() >= 30*24
	} else {
		// If the user is managing the bug,
		// more than 30 days since the issue was closed.
		_, ok := ClosedStatuses[issue.IssueState.Status]
		return ok &&
			now.Sub(issue.ModifiedTime.AsTime()).Hours() >= 30*24
	}
}

func (bm *BugManager) fetchIssues(ctx context.Context, requests []bugs.BugUpdateRequest) ([]*issuetracker.Issue, error) {
	issues := make([]*issuetracker.Issue, 0, len(requests))

	chunks := chunkRequests(requests)

	for _, chunk := range chunks {
		ids := make([]int64, len(chunk))
		for _, request := range chunk {
			id, err := strconv.Atoi(request.Bug.ID)
			if err != nil {
				return nil, errors.Annotate(err, "convert bug id to int").Err()
			}
			ids = append(ids, int64(id))
		}

		fetchedIssues, err := bm.client.BatchGetIssues(ctx, &issuetracker.BatchGetIssuesRequest{
			IssueIds: ids,
			View:     issuetracker.IssueView_FULL,
		})
		if err != nil {
			return nil, errors.Annotate(err, "fetch issues").Err()
		}
		issues = append(issues, fetchedIssues.Issues...)
	}
	return issues, nil
}

// chunkRequests creates chunks of bug requests that can be used to fetch issues.
func chunkRequests(requests []bugs.BugUpdateRequest) [][]bugs.BugUpdateRequest {
	// Calculate the number of chunks
	numChunks := (len(requests) / maxPageSize) + 1
	chunks := make([][]bugs.BugUpdateRequest, numChunks)
	total := len(requests)

	for i := 0; i < total; i += maxPageSize {
		var end int
		if i+maxPageSize < total {
			end = i + maxPageSize
		} else {
			end = total
		}
		chunks = append(chunks, requests[i:end])
	}

	return chunks
}

func (bm *BugManager) GetMergedInto(ctx context.Context, bug bugs.BugID) (*bugs.BugID, error) {
	// TODO implement
	panic("Method not implemented")
}

func (bm *BugManager) UpdateDuplicateSource(ctx context.Context, request bugs.UpdateDuplicateSourceRequest) error {
	// TODO implement
	panic("Method not implemented")
}

func (bm *BugManager) UpdateDuplicateDestination(ctx context.Context, destinationBug bugs.BugID) error {
	// TODO implement
	panic("Method not implemented")
}
