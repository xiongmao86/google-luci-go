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

// Package pubsub contains Pubsub-related functionality, including:
// - authorization of accounts to subscribe; and
// - pushing of Pubsub notifications when the AuthDB changes.
package pubsub

import (
	"context"
	"strings"

	"go.chromium.org/luci/common/errors"
	gcps "go.chromium.org/luci/common/gcloud/pubsub"
	"go.chromium.org/luci/gae/service/info"
)

const (
	// The topic name for AuthDB changes.
	AuthDBChangeTopicName = "auth-db-changed"

	// Prefixes to use for different identity types.
	ServiceAccountPrefix = "serviceAccount:"
	UserPrefix           = "user:"
)

// mockedPubsubClientKey is the context key to indicate using a mocked
// Pubsub client in tests.
var mockedPubsubClientKey = "mock Pubsub client key for testing only"

// IsAuthorizedSubscriber returns whether the account is authorized to
// subscribe to Pubsub notifications of AuthDB changes.
func IsAuthorizedSubscriber(ctx context.Context, email string) (authorized bool, retErr error) {
	client, err := newClient(ctx)
	if err != nil {
		return false, errors.Annotate(err, "error creating Pubsub client").Err()
	}
	defer func() {
		err := client.Close()
		if retErr == nil {
			retErr = err
		}
	}()

	authorized, err = client.IsAuthorizedSubscriber(ctx, emailToIAMIdentity(email))
	if err != nil {
		return false, errors.Annotate(err, "error checking subscriber authorization").Err()
	}
	return authorized, nil
}

// AuthorizeSubscriber authorizes the account to subscribe to Pubsub
// notifications of AuthDB changes.
//
// Note this does not actually create the subscription, but rather,
// makes the account eligible to subscribe.
func AuthorizeSubscriber(ctx context.Context, email string) (retErr error) {
	client, err := newClient(ctx)
	if err != nil {
		return errors.Annotate(err, "error creating Pubsub client").Err()
	}
	defer func() {
		err := client.Close()
		if retErr == nil {
			retErr = err
		}
	}()

	return client.AuthorizeSubscriber(ctx, emailToIAMIdentity(email))
}

// DeauthorizeSubscriber revokes the subscribing authorization for the
// account to Pubsub notifications of AuthDB changes (i.e. making it
// ineligible to subscribe).
func DeauthorizeSubscriber(ctx context.Context, email string) (retErr error) {
	client, err := newClient(ctx)
	if err != nil {
		return errors.Annotate(err, "error creating Pubsub client").Err()
	}
	defer func() {
		err := client.Close()
		if retErr == nil {
			retErr = err
		}
	}()

	return client.DeauthorizeSubscriber(ctx, emailToIAMIdentity(email))

}

// GetAuthDBChangeTopic constructs the full topic path for changes to
// the AuthDB.
func GetAuthDBChangeTopicName(ctx context.Context) string {
	return string(gcps.NewTopic(info.AppID(ctx), AuthDBChangeTopicName))
}

func emailToIAMIdentity(email string) string {
	if strings.HasSuffix(email, ".gserviceaccount.com") {
		return ServiceAccountPrefix + email
	}
	return UserPrefix + email
}

// newClient creates a new Pubsub client.
func newClient(ctx context.Context) (PubsubClient, error) {
	if mockClient, ok := ctx.Value(&mockedPubsubClientKey).(*MockPubsubClient); ok {
		// Return a mock Pubsub client for tests.
		return mockClient, nil
	}

	project := info.AppID(ctx)
	client, err := newProdClient(ctx, project)
	if err != nil {
		return nil, err
	}
	return client, nil
}
