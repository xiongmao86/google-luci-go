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

package spanutil

import (
	"context"
	"fmt"
	"os"

	sppb "google.golang.org/genproto/googleapis/spanner/v1"
	"google.golang.org/grpc"

	"go.chromium.org/luci/server/span"
)

// SpannerDefaultsInterceptor returns a gRPC interceptor that adds default
// Spanner request options to the context.
//
// The spanner request priority will be set according to requestPriority (e.g.
// "PRIORITY_MEDIUM" or "PRIORITY_HIGH").  The request tag will be set the to
// RPC method name.
//
// See also SetReqPri and SetReqTag in luci/server/span.
func SpannerDefaultsInterceptor(requestPriority string) grpc.UnaryServerInterceptor {
	priNum, ok := sppb.RequestOptions_Priority_value[requestPriority]
	if !ok {
		fmt.Fprintf(os.Stderr, "Unknown spanner request priority: %s. Ignoring.\n", requestPriority)
	}
	pri := sppb.RequestOptions_Priority(priNum)
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		ctx = span.SetReqPri(ctx, pri)
		ctx = span.SetReqTag(ctx, info.FullMethod)
		return handler(ctx, req)
	}
}
