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

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/third_party/google.golang.org/genproto/googleapis/devtools/issuetracker/v1"
	issuetrackerclient "go.chromium.org/luci/third_party/google.golang.org/google/devtools/issuetracker/v1"
)

// ClientWrapperInterface wraps the issuetrackerclient.Client to create a layer
// that makes it easier to test and swap the underlying implementation.
// It acts as a delegate to the actual implementation.
type ClientWrapperInterface interface {
	// Closes the underlying client.
	Close()
	// BatchGetIssues returns a list of issues matching the BatchGetIssuesRequest.
	BatchGetIssues(ctx context.Context, in *issuetracker.BatchGetIssuesRequest) (*issuetracker.BatchGetIssuesResponse, error)
	// GetIssue returns data about a single issue.
	GetIssue(ctx context.Context, in *issuetracker.GetIssueRequest) (*issuetracker.Issue, error)
	// CreateIssue creates an issue using the data provided.
	CreateIssue(ctx context.Context, in *issuetracker.CreateIssueRequest) (*issuetracker.Issue, error)
	// ModifyIssue modifies an issue using the data provided.
	ModifyIssue(ctx context.Context, in *issuetracker.ModifyIssueRequest) (*issuetracker.Issue, error)
	// ListIssueUpdates lists the updates which occured in an issue, it returns a delegate to an IssueUpdateIterator.
	// The iterator can be used to fetch IssueUpdates one by one.
	ListIssueUpdates(ctx context.Context, in *issuetracker.ListIssueUpdatesRequest) *IssueUpdateIteratorDelegate
	// CreateIssueComment creates an issue comment using the data provided.
	CreateIssueComment(ctx context.Context, in *issuetracker.CreateIssueCommentRequest) (*issuetracker.IssueComment, error)
	// ListIssueComments lists issue comments, it returns a delegate to an IssueCommentIterator.
	// The iterator can be used to fetch IssueComment one by one.
	ListIssueComments(ctx context.Context, in *issuetracker.ListIssueCommentsRequest) *IssueCommentIteratorDelegate
}

// An interface for the IssueCommentIterator.
type IssueCommentIteratorInterface interface {
	// Next returns the next comment in the list of comments.
	// If the error is iterator.Done, this means that the iterator is exhausted.
	// Once iterator.Done is returned, it will always be returned thereafter.
	Next() (*issuetracker.IssueComment, error)
}

// A delegate implementation for the issue comment iterator.
// Returns an issue comment that
type IssueCommentIteratorDelegate struct {
	Iterator IssueCommentIteratorInterface
}

// Next delegates to the Next() method of the delegate iterator.
func (d *IssueCommentIteratorDelegate) Next() (*issuetracker.IssueComment, error) {
	return d.Iterator.Next()
}

// An interface for an IssueUpdateIterator.
type IssueUpdateIteratorInterface interface {
	// Next returns the next update in the list of updates.
	// If the error is iterator.Done, this means that the iterator is exhausted.
	// Once iterator.Done is returned, it will always be returned thereafter.
	Next() (*issuetracker.IssueUpdate, error)
}

// A type that delegates to an underling IssueUpdateIteratorInterface.
// It doesn't decorate the methods and only delegate to the underlying iterator.
type IssueUpdateIteratorDelegate struct {
	Iterator IssueUpdateIteratorInterface
}

// Next delegates to the Next() method of the delegate iterator.
func (d *IssueUpdateIteratorDelegate) Next() (*issuetracker.IssueUpdate, error) {
	return d.Iterator.Next()
}

// An implementation of the client wrapper that uses the Client provided
// by issuetrackerclient package. This client acts as a delegate and
// a proxy to the actual implementation.
type ClientWrapper struct {
	Client *issuetrackerclient.Client
}

// NewClientWrapper returns a new ClientWrapper.
func NewClientWrapper(ctx context.Context) (*ClientWrapper, error) {
	client, err := issuetrackerclient.NewClient(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "create new wrapper client").Err()
	}
	return &ClientWrapper{
		Client: client,
	}, nil
}

func (w *ClientWrapper) Close() {
	w.Client.Close()
}

// BatchGetIssues delegates a call to Client.BatchGetIssues and
// returns the list of issues returned or the error that occured.
func (w *ClientWrapper) BatchGetIssues(ctx context.Context, in *issuetracker.BatchGetIssuesRequest) (*issuetracker.BatchGetIssuesResponse, error) {
	return w.Client.BatchGetIssues(ctx, in)
}

// GetIssue delegates a call to Client.GetIssue and returns the issue
// returned or the error that occured.
func (w *ClientWrapper) GetIssue(ctx context.Context, in *issuetracker.GetIssueRequest) (*issuetracker.Issue, error) {
	return w.Client.GetIssue(ctx, in)
}

// CreateIssue delegates a call to Client.CreateIssue and returns the
// issue that was created or the error that occured.
func (w *ClientWrapper) CreateIssue(ctx context.Context, in *issuetracker.CreateIssueRequest) (*issuetracker.Issue, error) {
	return w.Client.CreateIssue(ctx, in)
}

// ModifyIssue delegates a call to Client.ModifyIssue and returns the
// modified issue or the error that occured.
func (w *ClientWrapper) ModifyIssue(ctx context.Context, in *issuetracker.ModifyIssueRequest) (*issuetracker.Issue, error) {
	return w.Client.ModifyIssue(ctx, in)
}

// ListIssueUpdates delegates a call to Client.ListIssueUpdates and returns the
// issue updates iterator delegate.
func (w *ClientWrapper) ListIssueUpdates(ctx context.Context, in *issuetracker.ListIssueUpdatesRequest) *IssueUpdateIteratorDelegate {
	it := w.Client.ListIssueUpdates(ctx, in)
	return &IssueUpdateIteratorDelegate{
		Iterator: it,
	}
}

// CreateIssueComment delegates a call to Client.CreateIssueComment and returns
// the comment that was created or the error that occured.
func (w *ClientWrapper) CreateIssueComment(ctx context.Context, in *issuetracker.CreateIssueCommentRequest) (*issuetracker.IssueComment, error) {
	return w.Client.CreateIssueComment(ctx, in)
}

// ListIssueComments delegates a call to Client.ListIssueComments and returns
// the issue comment iterator delegate.
func (w *ClientWrapper) ListIssueComments(ctx context.Context, in *issuetracker.ListIssueCommentsRequest) *IssueCommentIteratorDelegate {
	it := w.Client.ListIssueComments(ctx, in)
	return &IssueCommentIteratorDelegate{
		Iterator: it,
	}
}
