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
//
// To further cut down on spam, this is also rate-limits the deprecated field
// detection to no more than once per 10s, per (peer identity x request type).
// This rate limit only applies to this process, though, so if your service has
// many different processes you may see a burst of logged warnings.
package protolog

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/proto/protowalk"
	"go.chromium.org/luci/server/auth"
)

type throttleKey struct {
	peer identity.Identity
	typ  reflect.Type
}

type throttleEntry struct {
	limit   *rate.Limiter
	ignored atomic.Int64
}

func (te *throttleEntry) shouldGo() (*rate.Reservation, int64) {
	res := te.limit.Reserve()
	if res.OK() && res.Delay() == 0 {
		return res, te.ignored.Swap(0)
	}

	res.Cancel()
	te.ignored.Add(1)
	return nil, 0
}

var throttleRate = rate.Every(10 * time.Second)

var throttleMu sync.RWMutex
var throttle = map[throttleKey]*throttleEntry{}

func getThrottle(peer identity.Identity, typ reflect.Type) *throttleEntry {
	key := throttleKey{peer, typ}
	throttleMu.RLock()
	te := throttle[key]
	throttleMu.RUnlock()

	if te != nil {
		return te
	}

	throttleMu.Lock()
	defer throttleMu.Unlock()

	te = throttle[key]
	if te != nil {
		return te
	}

	te = &throttleEntry{
		limit: rate.NewLimiter(throttleRate, 1),
	}
	throttle[key] = te
	return te
}

func log(ctx context.Context, req any) {
	msg, ok := req.(proto.Message)
	if !ok {
		return
	}

	peer := auth.CurrentIdentity(ctx)
	typ := reflect.TypeOf(msg)

	res, ignored := getThrottle(peer, typ).shouldGo()
	if res == nil {
		return
	}
	results := protowalk.Fields(msg, &protowalk.DeprecatedProcessor{})[0]
	if len(results) == 0 {
		// nothing to report for this particular request, cancel the reservation
		res.Cancel()
		return
	}

	ignoreMsg := ""
	if ignored > 0 {
		ignoreMsg = fmt.Sprintf(" (throttle ignored %d similar events for this user)", ignored)
	}

	logging.Warningf(ctx, "grpc/protolog: in request %s for %s%s:", typ, peer, ignoreMsg)
	for _, result := range results {
		logging.Warningf(ctx, "|| %s", result)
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
