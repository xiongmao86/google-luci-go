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
// detection to no more than once per 10s, per (user agent x request type).
// This rate limit only applies to this process, though, so if your service has
// many different processes you may see a burst of logged warnings.
package protolog

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/caching/lru"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/proto/protowalk"
)

var minInterval = 10 * time.Second

var protoMessageType = reflect.TypeFor[proto.Message]()

type throttleKey struct {
	userAgent string
	msgD      protoreflect.MessageDescriptor
}

type throttleEntry struct {
	mu sync.Mutex

	// zero or a time when we did our last log.
	lastLog time.Time
	ignored int64
}

type deprecationLogger struct {
	walkers map[protoreflect.MessageDescriptor]*protowalk.DynamicWalker

	throttles *lru.Cache[throttleKey, *throttleEntry]
}

func (l *deprecationLogger) log(ctx context.Context, req any) {
	msg, ok := req.(proto.Message)
	if !ok {
		return
	}

	agent := "<UNKNOWN>"
	md, ok := metadata.FromIncomingContext(ctx)
	if ok {
		agentValues := md.Get("user-agent")
		if len(agentValues) > 0 {
			agent = agentValues[0]
		}
	}
	msgD := msg.ProtoReflect().Descriptor()
	walker, ok := l.walkers[msgD]
	if !ok {
		return
	}

	// NOTE: We expect this to take between 10 and 4000ns, scaling with the number
	// of fields marked 'deprecated' in the message.
	results := walker.MustExecute(msg)[0]
	if len(results) == 0 {
		// Nothing to log.
		return
	}

	shouldLog, ignored := func() (shouldLog bool, ignored int64) {
		now := clock.Now(ctx)
		key := throttleKey{agent, msgD}
		throttle, _ := l.throttles.GetOrCreate(ctx, key, func() (v *throttleEntry, exp time.Duration, err error) {
			// We want to keep the entry for 2x the minInterval - if users are calling
			// less frequently then this, then we'll always log them anyway. It's
			// possible we'll lose some amount of `ignored` this way, but that's fine.
			return &throttleEntry{}, 2 * minInterval, nil
		})

		throttle.mu.Lock()
		defer throttle.mu.Unlock()

		if throttle.lastLog.IsZero() || now.Sub(throttle.lastLog) > minInterval {
			// something to log, set lastLog to now
			throttle.lastLog = now
			ignored = throttle.ignored
			throttle.ignored = 0
			return true, ignored
		}

		// we're throttled, so bump ignored and return
		throttle.ignored += 1
		return false, 0
	}()

	if shouldLog {
		ignoreMsg := ""
		if ignored > 0 {
			ignoreMsg = fmt.Sprintf(" (ignored %d)", ignored)
		}

		fields := make([]string, len(results))
		for i, rslt := range results {
			fields[i] = rslt.Path.String()
		}

		logging.Fields{
			"messageType":      string(msgD.FullName()),
			"deprecatedFields": fields,
		}.Warningf(ctx, "%s%s: deprecated fields set: %q", msgD.FullName(), ignoreMsg, fields)
	}
}

func makeDeprecationLogger(msgDescriptors []protoreflect.MessageDescriptor) *deprecationLogger {
	l := &deprecationLogger{
		make(map[protoreflect.MessageDescriptor]*protowalk.DynamicWalker, len(msgDescriptors)),
		lru.New[throttleKey, *throttleEntry](100 * len(msgDescriptors)),
	}
	for _, desc := range msgDescriptors {
		l.walkers[desc] = protowalk.NewDynamicWalker(desc, protowalk.DeprecatedProcessor{})
	}
	return l
}

type streamWrapper struct {
	grpc.ServerStream
	l *deprecationLogger
}

func (s streamWrapper) RecvMsg(m any) error {
	err := s.ServerStream.RecvMsg(m)
	if err != nil {
		return err
	}
	s.l.log(s.Context(), m)
	return nil
}

// extractDescriptors extracts the request proto.Message descriptors from a set
// of grpc.ServiceDesc's.
//
// This supports unary and streaming RPCs of all known generated code flavors.
func extractDescriptors(serviceDescs []*grpc.ServiceDesc) []protoreflect.MessageDescriptor {
	toAlloc := 0
	for _, srvDesc := range serviceDescs {
		toAlloc += len(srvDesc.Methods) + len(srvDesc.Streams)
	}
	msgDescs := make([]protoreflect.MessageDescriptor, 0, toAlloc)

	for _, srvDesc := range serviceDescs {
		typ := reflect.TypeOf(srvDesc.HandlerType).Elem() // HandlerType is *InterfaceType
		if typ.Kind() != reflect.Interface {
			continue
		}
		for methodIdx := range typ.NumMethod() {
			mType := typ.Method(methodIdx).Type
			// scan all arguments - we are looking for either:
			//   * an argument type which implements proto.Message; OR
			//   * an argument type which has a `Recv` method which returns a proto
			//     message type.
			for argIdx := range mType.NumIn() {
				arg := mType.In(argIdx)
				if arg.Implements(protoMessageType) {
					// cool - this is a proto message
				} else if recvMethod, ok := arg.MethodByName("Recv"); ok {
					// This argument implements Recv(). Check that it has at least return
					// value, and that the first return value is a proto.
					recvType := recvMethod.Type
					if recvType.NumOut() == 0 {
						// This Recv() method returns no values - skip this argument.
						continue
					}
					arg = recvType.Out(0)
					if !arg.Implements(protoMessageType) {
						// This Recv() method's first return value is not a proto Message
						// - skip this argument.
						continue
					}
				} else {
					// this argument is neither a proto Message nor a Recv-er, skip it.
					continue
				}
				msgDescs = append(msgDescs, reflect.Zero(arg).Interface().(proto.Message).ProtoReflect().Descriptor())
				break
			}
		}
	}
	return msgDescs
}

func MakeDeprecationLoggerInterceptors(serviceDescs []*grpc.ServiceDesc) (grpc.UnaryServerInterceptor, grpc.StreamServerInterceptor) {
	l := makeDeprecationLogger(extractDescriptors(serviceDescs))

	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
			l.log(ctx, req)
			return handler(ctx, req)
		}, func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
			return handler(srv, streamWrapper{ss, l})
		}
}
