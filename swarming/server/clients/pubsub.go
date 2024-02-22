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

// Package clients contains the clients or client wrappers used by Swarming.
package clients

import (
	"context"
	"regexp"

	"cloud.google.com/go/pubsub"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/grpcmon"
)

var (
	mockPubsubClientKey = "mock pubsub clients key for testing only"
	// topicNameRE is the full topic name regex.
	topicNameRE = regexp.MustCompile(`^projects/(.*)/topics/(.*)$`)
)

// NewPubsubClient creates a pubsub client.
func NewPubsubClient(ctx context.Context, cloudProject string, creds credentials.PerRPCCredentials) (*pubsub.Client, error) {
	if mockClients, ok := ctx.Value(&mockPubsubClientKey).(map[string]*pubsub.Client); ok {
		if mockClient, exist := mockClients[cloudProject]; exist {
			return mockClient, nil
		}
		return nil, errors.Reason("couldn't find mock pubsub client for %s", cloudProject).Err()
	}

	client, err := pubsub.NewClient(
		ctx, cloudProject,
		option.WithGRPCDialOption(grpc.WithStatsHandler(&grpcmon.ClientRPCStatsMonitor{})),
		option.WithGRPCDialOption(grpc.WithUnaryInterceptor(otelgrpc.UnaryClientInterceptor())),
		option.WithGRPCDialOption(grpc.WithStreamInterceptor(otelgrpc.StreamClientInterceptor())),
		option.WithGRPCDialOption(grpc.WithPerRPCCredentials(creds)),
	)
	if err != nil {
		return nil, err
	}
	return client, nil
}

func ParsePubSubTopicName(topic string) (string, string, error) {
	matches := topicNameRE.FindAllStringSubmatch(topic, -1)
	if matches == nil || len(matches[0]) != 3 {
		return "", "", errors.Reason("topic %q does not match %q", topic, topicNameRE).Err()
	}

	return matches[0][1], matches[0][2], nil
}
