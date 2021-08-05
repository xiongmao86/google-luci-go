// Copyright 2021 The LUCI Authors.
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

// Package pubsub handles publishing messages for CV events.
package pubsub

import (
	"context"

	"cloud.google.com/go/pubsub"
	"google.golang.org/api/option"
	"google.golang.org/grpc"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/grpcmon"
	"go.chromium.org/luci/server/auth"
)

const (
	// v1RunEnded is the v1 topic nmae for RunEnded events.
	v1RunEnded = "v1.run_ended"
)

// Client wraps the Google pubsub.Client, and provide utility functions for
// the pubsub client.
type Client interface {
	// RunEnded returns the topic for RunEnded events.
	RunEnded() Topic
}

// Topic wraps the Google pubsub.Topic and defines a set of the functions that
// are used in CV.
type Topic interface {
	Publish(context.Context, *pubsub.Message) PublishResult
}

// PublishResult wraps the Google pubsub.PublishResult and defines a set of
// the functions that are used in CV.
type PublishResult interface {
	// Get returns the server-generated message ID and/or error result of
	// a Publish call.
	Get(context.Context) (string, error)
}

// NewClient constructs a PubSub client.
func NewClient(ctx context.Context, cloudProject string) (Client, error) {
	creds, err := auth.GetPerRPCCredentials(ctx, auth.AsSelf, auth.WithScopes(auth.CloudOAuthScopes...))
	if err != nil {
		return nil, errors.Annotate(err, "failed to initialize credentials").Err()
	}
	client, err := pubsub.NewClient(ctx, cloudProject,
		option.WithGRPCDialOption(grpcmon.WithClientRPCStatsMonitor()),
		option.WithGRPCDialOption(grpc.WithPerRPCCredentials(creds)),
	)
	if err != nil {
		return nil, errors.Annotate(err, "failed to create PubSub client").Err()
	}
	return &pubsubClient{
		psc:      client,
		runEnded: &pubsubTopic{client.Topic(v1RunEnded)},
	}, nil
}

type pubsubClient struct {
	psc      *pubsub.Client
	runEnded Topic
}

func (psc *pubsubClient) RunEnded() Topic {
	return psc.runEnded
}

type pubsubTopic struct {
	topic *pubsub.Topic
}

func (pt *pubsubTopic) Publish(ctx context.Context, msg *pubsub.Message) PublishResult {
	// TODO(ddoman): implement retry
	return pt.topic.Publish(ctx, msg)
}
