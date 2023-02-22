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
	"log"
	"time"

	"github.com/google/s2a-go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/oauth"
	"google.golang.org/protobuf/proto"
)

const (
	echoServerAddr = "bifrost-echo-c2p.mtls.googleapis.com:443"
	s2aServerAddr  = "metadata.google.internal:80"
)

func TestBuganizerConnection(ctx context.Context) (bool, error) {
	var opts []grpc.DialOption

	perRPCCreds, err := oauth.NewApplicationDefault(context.Background(),
		"https://www.googleapis.com/auth/cloud-platform",
		"https://www.googleapis.com/auth/bifrost")
	if err != nil {
		return false, err
	}
	opts = append(opts, grpc.WithPerRPCCredentials(perRPCCreds))

	clientOpts := &s2a.ClientOptions{
		S2AAddress: s2aServerAddr,
	}
	creds, err := s2a.NewClientCreds(clientOpts)
	if err != nil {
		return false, err
	}
	opts = append(opts,
		grpc.WithTransportCredentials(creds),
		grpc.WithBlock(),
		grpc.WithReturnConnectionError(),
		grpc.WithDisableRetry(),
	)

	ctx, _ = context.WithTimeout(ctx, time.Second*10)

	conn, err := grpc.DialContext(ctx, echoServerAddr, opts...)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	client := NewProxyClient(conn)
	response, err := client.Info(ctx, &InfoRequest{Request: proto.String("echo")})
	if err != nil {
		log.Default().Fatalf("Error while calling Bifrost Echo service: %v", err)
	}

	// Return the response to the caller.
	log.Default().Printf("Received response from Bifrost Echo service: %q", response)
	if err != nil {
		log.Default().Fatalf("Failed to marshal response: %v", err)
	}
	return true, nil
}