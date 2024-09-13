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

// Package protolog has protobuf logging functions.
//
// Currently this only has a set of grpc interceptors which will log when the
// client populates deprecated fields (i.e. fields in the request proto which
// were marked with the field option `[deprecated = true]`.
//
// The implementation uses the go.chromium.org/luci/common/proto/protowalk
// library which caches {Message x Processor} so in the average case this will
// only touch O(F) fields in the message where F are fields marked as
// deprecated. This means that the per-request overhead for request messages
// with no deprecated field option is ~zero.
package protolog

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/proto/protowalk"
)

func log(ctx context.Context, req any) {
	if msg, ok := req.(proto.Message); ok {
		for _, result := range protowalk.Fields(msg, &protowalk.DeprecatedProcessor{})[0] {
			logging.Warningf(ctx, "in request: %T%s", msg, result)
		}
	}
}

// UnaryDeprecatedFieldLogInterceptor is a grpc.UnaryServerInterceptor that
// logs all populated fields in the request which were marked with the protobuf
// standard `[deprecated = true]` field option.
func UnaryDeprecatedFieldLogInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	log(ctx, req)
	return handler(ctx, req)
}

type streamWrapper struct {
	grpc.ServerStream
}

func (s streamWrapper) RecvMsg(m any) error {
	err := s.ServerStream.RecvMsg(m)
	if err != nil {
		return err
	}
	log(s.Context(), m)
	return nil
}

// StreamDeprecatedFieldLogInterceptor is a grpc.StreamServerInterceptor that
// logs all populated fields in the request which were marked with the protobuf
// standard `[deprecated = true]` field option.
func StreamDeprecatedFieldLogInterceptor(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	return handler(srv, streamWrapper{ss})
}
