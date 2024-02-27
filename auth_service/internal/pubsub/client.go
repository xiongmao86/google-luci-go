// Copyright 2024 The LUCI Authors.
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

package pubsub

import (
	"context"

	"cloud.google.com/go/pubsub"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/errors"
)

const (
	SubscriberRole = "roles/pubsub.subscriber"
)

// PubsubClient abstracts functionality to connect with Pubsub.
//
// Non-production implementations are used for unit testing.
type PubsubClient interface {
	// GetProject returns the Project ID used to create the client.
	GetProject() string

	// Close closes the connection to the Pubsub server.
	Close() error

	// Returns whether the given identity is authorized to subscribe to
	// Pubsub notifications of AuthDB changes.
	IsAuthorizedSubscriber(ctx context.Context, identity string) (bool, error)

	// Authorizes the given identity to subscribe to Pubsub notifications
	// of AuthDB changes.
	//
	// Note this does not actually create the subscription, but rather,
	// makes the account eligible to subscribe.
	AuthorizeSubscriber(ctx context.Context, identity string) error

	// Revokes the subscribing authorization for the given identity to
	// Pubsub notifications of AuthDB changes (i.e. making it
	// ineligible to subscribe).
	DeauthorizeSubscriber(ctx context.Context, identity string) error
}

type prodClient struct {
	project    string
	baseClient *pubsub.Client
}

// newProdClient creates a new production Pubsub client (not a mock).
func newProdClient(ctx context.Context, project string) (*prodClient, error) {
	client, err := pubsub.NewClient(ctx, project)
	if err != nil {
		return nil, errors.Annotate(err, "failed to create PubSub client for project %s", project).Err()
	}

	return &prodClient{
		project:    project,
		baseClient: client,
	}, nil
}

func (c *prodClient) GetProject() string {
	return c.project
}

func (c *prodClient) Close() error {
	if c.baseClient != nil {
		if err := c.baseClient.Close(); err != nil {
			return errors.Annotate(err, "error closing PubSub client").Err()
		}
		c.baseClient = nil
	}
	return nil
}

func (c *prodClient) IsAuthorizedSubscriber(ctx context.Context, identity string) (bool, error) {
	if c.baseClient == nil {
		return false, status.Error(codes.Internal, "aborting - no PubSub client")
	}

	policy, err := c.baseClient.Topic(AuthDBChangeTopicName).IAM().Policy(ctx)
	if err != nil {
		return false, errors.Annotate(err, "error getting PubSub topic IAM policy").Err()
	}

	return policy.HasRole(identity, SubscriberRole), nil
}

func (c *prodClient) AuthorizeSubscriber(ctx context.Context, identity string) error {
	if c.baseClient == nil {
		return status.Error(codes.Internal, "aborting - no PubSub client")
	}

	topicIAM := c.baseClient.Topic(AuthDBChangeTopicName).IAM()
	policy, err := topicIAM.Policy(ctx)
	if err != nil {
		return errors.Annotate(err, "error getting PubSub topic IAM policy").Err()
	}

	if policy.HasRole(identity, SubscriberRole) {
		// Already authorized to subscribe.
		return nil
	}

	policy.Add(identity, SubscriberRole)
	if err := topicIAM.SetPolicy(ctx, policy); err != nil {
		return errors.Annotate(err, "error setting PubSub topic IAM policy to authorize %s", identity).Err()
	}

	return nil
}

func (c *prodClient) DeauthorizeSubscriber(ctx context.Context, identity string) error {
	if c.baseClient == nil {
		return status.Error(codes.Internal, "aborting - no PubSub client")
	}

	topicIAM := c.baseClient.Topic(AuthDBChangeTopicName).IAM()
	policy, err := topicIAM.Policy(ctx)
	if err != nil {
		return errors.Annotate(err, "error getting PubSub topic IAM policy").Err()
	}

	if !policy.HasRole(identity, SubscriberRole) {
		// Already unauthorized to subscribe.
		return nil
	}

	policy.Remove(identity, SubscriberRole)
	if err := topicIAM.SetPolicy(ctx, policy); err != nil {
		return errors.Annotate(err, "error setting PubSub topic IAM policy to deauthorize %s", identity).Err()
	}

	return nil
}
