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
	"time"

	"github.com/google/s2a-go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/oauth"
)

const (
	echoServerAddr = "dns:///bifrost-echo-c2p.mtls.googleapis.com:443"
	s2aServerAddr  = "metadata.google.internal:80"
)

func TestBuganizerConnection(ctx context.Context) (bool, error) {
	var opts []grpc.DialOption

	perRPCCreds, err := oauth.NewApplicationDefault(context.Background(), "https://www.googleapis.com/auth/cloud-platform")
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
	// resp := new(EchoResponse)
	// err = conn.Invoke(ctx, "/v1/echo", &EchoRequest{
	// 	Request: "echo",
	// }, resp)
	// if err != nil {
	// 	return false, err
	// }
	// log.Default().Print(resp.Response)
	return true, nil
}
