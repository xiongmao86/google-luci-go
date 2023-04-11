// Copyright 2023 The LUCI Authors.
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

package resultdb

import (
	"context"
	"fmt"
	"net/http"

	"go.chromium.org/luci/grpc/prpc"
	resultdbpb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/auth"
)

var resultDbClientContextKey = "context key for ResultDB client"

// resultDbClientFactory is a function that returns a ResultDB RPC client.
type resultDbClientFactory func(c context.Context, host string, as auth.RPCAuthorityKind, opts ...auth.RPCOption) (resultdbpb.ResultDBClient, error)

func ProdResultDBClientFactory(c context.Context, host string, as auth.RPCAuthorityKind, opts ...auth.RPCOption) (resultdbpb.ResultDBClient, error) {
	t, err := auth.GetRPCTransport(c, as, opts...)
	if err != nil {
		return nil, err
	}
	rpcOpts := prpc.DefaultOptions()
	rpcOpts.PerRPCTimeout = rdbRPCTimeout
	return resultdbpb.NewResultDBClient(&prpc.Client{
		C:       &http.Client{Transport: t},
		Host:    host,
		Options: rpcOpts,
	}), nil
}

// WithResultDBClientFactory installs a ResultDB RPC client in the context.
func WithResultDBClientFactory(c context.Context, factory resultDbClientFactory) context.Context {
	return context.WithValue(c, &resultDbClientContextKey, factory)
}

// ResultDBClient constructs a ResultDB PRC client of the specified host with
// the factory installed in the context.
func ResultDBClient(c context.Context, host string, as auth.RPCAuthorityKind, opts ...auth.RPCOption) (resultdbpb.ResultDBClient, error) {
	factory, ok := c.Value(&resultDbClientContextKey).(resultDbClientFactory)
	if !ok {
		return nil, fmt.Errorf("no ResultDB client factory found in context")
	}
	return factory(c, host, as, opts...)
}

// GetResultDBClient returns a ResultDB PRC client with the host and factory
// configured in the context.
func GetResultDBClient(c context.Context) (resultdbpb.ResultDBClient, error) {
	host, err := GetHost(c)
	if err != nil {
		return nil, err
	}
	client, err := ResultDBClient(c, host, auth.AsUser)
	if err != nil {
		return nil, err
	}
	return client, nil
}
