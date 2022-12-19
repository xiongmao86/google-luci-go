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
	"fmt"

	grpc "google.golang.org/grpc"
	emptypb "google.golang.org/protobuf/types/known/emptypb"

	"go.chromium.org/luci/analysis/internal/bugs"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/third_party/google.golang.org/genproto/googleapis/devtools/issuetracker/v1"
)

type fakeIssuetrackerClient struct {
	FakeStore FakeIssueStore
}

func NewFakeIssuetrackerClient() *fakeIssuetrackerClient {
	issueStore := NewFakeIssueStore()
	return &fakeIssuetrackerClient{
		FakeStore: *issueStore,
	}
}

func (fic *fakeIssuetrackerClient) GetComponent(ctx context.Context, in *issuetracker.GetComponentRequest, opts ...grpc.CallOption) (*issuetracker.Component, error) {
	panic("Method not implemented")
}

func (fic *fakeIssuetrackerClient) ListIssues(ctx context.Context, in *issuetracker.ListIssuesRequest, opts ...grpc.CallOption) (*issuetracker.ListIssuesResponse, error) {
	panic("Method not implemented")
}

func (fic *fakeIssuetrackerClient) BatchGetIssues(ctx context.Context, in *issuetracker.BatchGetIssuesRequest, opts ...grpc.CallOption) (*issuetracker.BatchGetIssuesResponse, error) {
	issues, err := fic.FakeStore.BatchGetIssues(in.IssueIds)
	if err != nil {
		return nil, errors.Annotate(err, "fake batch get issues").Err()
	}
	return &issuetracker.BatchGetIssuesResponse{
		Issues: issues,
	}, nil
}

func (fic *fakeIssuetrackerClient) GetIssue(ctx context.Context, in *issuetracker.GetIssueRequest, opts ...grpc.CallOption) (*issuetracker.Issue, error) {
	issueData, err := fic.FakeStore.GetIssue(in.IssueId)
	if err != nil {
		return nil, errors.Annotate(err, "fake get issue").Err()
	}
	return issueData.Issue, nil
}

// CreateIssue creates an issue in the in-memory store.
func (fic *fakeIssuetrackerClient) CreateIssue(ctx context.Context, in *issuetracker.CreateIssueRequest, opts ...grpc.CallOption) (*issuetracker.Issue, error) {
	return fic.FakeStore.StoreIssue(in.Issue), nil
}

// ModifyIssue modifies and issue in the in-memory store.
// This method handles a specific set of updates,
// please check the implementation and add any
// required field to the set of known fields.
func (fic *fakeIssuetrackerClient) ModifyIssue(ctx context.Context, in *issuetracker.ModifyIssueRequest, opts ...grpc.CallOption) (*issuetracker.Issue, error) {
	issueData, err := fic.FakeStore.GetIssue(in.IssueId)
	if err != nil {
		return nil, errors.Annotate(err, "fake modify issue").Err()
	}
	if issueData.ShouldFailUpdates {
		return nil, errors.New("Issue is set to fail updates.")
	}
	issue := issueData.Issue
	var updated int
	// The fields in the switch statement are the only
	// fields supported by the method.
	for _, addPath := range in.AddMask.Paths {
		switch addPath {
		case "status":
			if issue.IssueState.Status != in.Add.Status {
				issue.IssueState.Status = in.Add.Status
				updated = 1
				issue.ModifiedTime = bugs.GetFixedNowTimestamp()
			}
		case "priority":
			if issue.IssueState.Priority != in.Add.Priority {
				issue.IssueState.Priority = in.Add.Priority
				updated = 1
				issue.ModifiedTime = bugs.GetFixedNowTimestamp()
			}
		default:
			return nil, errors.New(fmt.Sprintf("Unsupported issue field: %s", addPath))
		}
	}
	if in.IssueComment != nil {
		issueData.Comments = append(issueData.Comments, in.IssueComment)
	}
	issueData.Updates += updated
	return issue, nil
}

func (fic *fakeIssuetrackerClient) CreateIssueRelationship(ctx context.Context, in *issuetracker.CreateIssueRelationshipRequest, opts ...grpc.CallOption) (*issuetracker.IssueRelationship, error) {
	panic("Method not implemented")
}

func (fic *fakeIssuetrackerClient) ListIssueUpdates(ctx context.Context, in *issuetracker.ListIssueUpdatesRequest, opts ...grpc.CallOption) (*issuetracker.ListIssueUpdatesResponse, error) {
	issueUpdates, err := fic.FakeStore.ListIssueUpdates(in.IssueId)
	if err != nil {
		return nil, errors.Annotate(err, "fake list issue updates").Err()
	}
	return &issuetracker.ListIssueUpdatesResponse{
		IssueUpdates: issueUpdates,
	}, nil
}

func (fic *fakeIssuetrackerClient) CreateIssueComment(ctx context.Context, in *issuetracker.CreateIssueCommentRequest, opts ...grpc.CallOption) (*issuetracker.IssueComment, error) {
	issueData, err := fic.FakeStore.GetIssue(in.IssueId)
	if err != nil {
		return nil, errors.Annotate(err, "fake create issue comment").Err()
	}
	in.Comment.IssueId = in.IssueId
	issueData.Comments = append(issueData.Comments, in.Comment)
	return in.Comment, nil
}

func (fic *fakeIssuetrackerClient) ListIssueComments(ctx context.Context, in *issuetracker.ListIssueCommentsRequest, opts ...grpc.CallOption) (*issuetracker.ListIssueCommentsResponse, error) {
	issueData, err := fic.FakeStore.GetIssue(in.IssueId)
	if err != nil {
		return nil, errors.Annotate(err, "fake create issue comment").Err()
	}

	return &issuetracker.ListIssueCommentsResponse{
		IssueComments: issueData.Comments,
	}, nil
}

func (fic *fakeIssuetrackerClient) ListAttachments(ctx context.Context, in *issuetracker.ListAttachmentsRequest, opts ...grpc.CallOption) (*issuetracker.ListAttachmentsResponse, error) {
	panic("Method not implemented")
}

func (fic *fakeIssuetrackerClient) CreateHotlistEntry(ctx context.Context, in *issuetracker.CreateHotlistEntryRequest, opts ...grpc.CallOption) (*issuetracker.HotlistEntry, error) {
	panic("Method not implemented")
}

func (fic *fakeIssuetrackerClient) DeleteHotlistEntry(ctx context.Context, in *issuetracker.DeleteHotlistEntryRequest, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	panic("Method not implemented")
}

func (fic *fakeIssuetrackerClient) ListIssueRelationships(ctx context.Context, in *issuetracker.ListIssueRelationshipsRequest, opts ...grpc.CallOption) (*issuetracker.ListIssueRelationshipsResponse, error) {
	panic("Method not implemented")
}
