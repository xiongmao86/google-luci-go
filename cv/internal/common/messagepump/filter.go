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

package messagepump

import (
	"context"
	"sync"
	"time"

	"cloud.google.com/go/pubsub"
	"github.com/gomodule/redigo/redis"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/redisconn"
)

// BatchingRedisFilter gets values in redis and applies them a custom function.
//
// It batches redis get operations for better throughput.
type BatchingRedisFilter struct {
	// GetKey is a function that given a pubsub message obtains a key that can
	// be checked in redis.
	GetKey func(context.Context, *pubsub.Message) string

	// EvalVal is a function that, given a redis key and its retrieved value,
	// decides whether the corresponding message ought to be processed.
	// returning a non-nil error implies that this cannot be decided.
	EvalVal func(context.Context, string, string) (bool, error)

	currBatch     *batch
	currBatchLock sync.Mutex
}

type batch struct {
	values map[string]string
	done   chan struct{}
	lock   sync.Mutex
	err    error
}

// Filter is a filter function to be used with MessagePump.
func (brf *BatchingRedisFilter) Filter(ctx context.Context, msg *pubsub.Message) (bool, error) {
	key := brf.GetKey(ctx, msg)
	val, err := brf.batchGet(ctx, key)
	if err != nil {
		return false, err
	}
	return brf.EvalVal(ctx, key, val)
}

func (brf *BatchingRedisFilter) batchGet(ctx context.Context, key string) (string, error) {
	brf.currBatchLock.Lock()
	if brf.currBatch == nil {
		brf.currBatch = &batch{}
	}
	b := brf.currBatch
	brf.currBatchLock.Unlock()

	b.lock.Lock()
	b.values[key] = ""
	b.lock.Unlock()

	select {
	case <-b.done:
		return b.values[key], b.err
	case <-time.After(100 * time.Millisecond):
	}
	b.lock.Lock()
	defer b.lock.Unlock()

	select {
	case <-b.done:
		return b.values[key], b.err
	default:
	}

	brf.currBatchLock.Lock()
	if brf.currBatch == b {
		brf.currBatch = nil
	}
	brf.currBatchLock.Unlock()

	conn, err := redisconn.Get(ctx)
	if err != nil {
		b.err = err
		return "", err
	}

	allKeys := make([]interface{}, 0, len(b.values))
	for k := range b.values {
		allKeys = append(allKeys, k)
	}
	vals, err := redis.Values(conn.Do("MGET", allKeys...))
	if connErr := conn.Close(); connErr != nil {
		b.err = connErr
		return "", b.err
	}
	if err != nil {
		b.err = err
		return "", b.err
	}

	if len(vals) != len(allKeys) {
		b.err = errors.Reason("redis responded to an MGET with the wrong number of values").Err()
		return "", b.err
	}
	for i, k := range allKeys {
		b.values[k.(string)] = vals[i].(string)
	}
	close(b.done)
	return b.values[key], b.err
}
