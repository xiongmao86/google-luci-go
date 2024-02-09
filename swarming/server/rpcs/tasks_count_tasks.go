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

package rpcs

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/caching"

	apipb "go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/acls"
	"go.chromium.org/luci/swarming/server/model"
)

const CountTasksCacheTTLSecs = 24 * 60 * 60

// getPoolsFromTags searches tags for pools.
func getPoolsFromTags(tags []string) []string {
	resp := []string{}
	existsPool := false
	for _, v := range tags {
		if strings.HasPrefix(v, "pool:") {
			resp = append(resp, strings.Replace(v, "pool:", "", 1))
			existsPool = true
		}
	}
	if !existsPool {
		return nil
	}
	return resp
}

// createCacheKey creates a cache key for a given request.
func createCacheKey(ctx context.Context, req *apipb.TasksCountRequest) string {
	// Set the End time if none is provided.
	// The set end time will be clock.Now floored to the nearest minute.
	var end *timestamppb.Timestamp
	if req.End != nil {
		end = req.End
	} else {
		end = timestamppb.New(clock.Now(ctx).Truncate(time.Minute))
	}
	// Sort the tags first.
	sort.Slice(req.Tags, func(i, j int) bool {
		return i < j
	})
	return fmt.Sprintf("%v/%s/%s/%s", req.Tags, req.State.String(), req.Start.String(), end.String())
}

// getTaskCountFromCache checks the cache for a cached response. If none exists,
// the count is performed then stored in the cache. The error returned from getTaskCountFromCache
// is a grpc status error and should be returned as is by the RPC.
func getTaskCountFromCache(ctx context.Context, req *apipb.TasksCountRequest, cache caching.BlobCache) (*apipb.TasksCount, error) {
	cacheKey := createCacheKey(ctx, req)
	// Check the cache if there is a cached response.
	var err error
	respCached, err := cache.Get(ctx, cacheKey)
	switch {
	case errors.Is(err, caching.ErrCacheMiss): // no-op, continue
	case err != nil:
		logging.Errorf(ctx, "Error geting cached response: %s", err)
		return nil, status.Error(codes.Internal, "caching error")
	case respCached != nil:
		tc := &apipb.TasksCount{}
		if err := proto.Unmarshal(respCached, tc); err != nil {
			logging.Errorf(ctx, "Error unmarshaling cached responses: %s", err)
			return nil, status.Error(codes.Internal, "error unmarshaling cached responses")
		}
		return tc, nil
	}
	if req.End == nil {
		req.End = timestamppb.New(clock.Now(ctx))
	}
	query, err := model.GetTaskResultSummaryQuery(
		ctx,
		&model.TaskResultSummaryQueryFilters{
			Start: req.Start,
			End:   req.End,
			State: req.State,
			Tags:  req.Tags,
		},
	)
	if err != nil {
		logging.Errorf(ctx, "Error creating TaskResultSummary query: %s", err)
		return nil, status.Errorf(codes.Internal, "error in query")
	}
	count, err := datastore.Count(ctx, query.KeysOnly(true))
	if err != nil {
		logging.Errorf(ctx, "Error in TaskResultSummary query: %s", err)
		return nil, status.Errorf(codes.Internal, "error in query")
	}
	tc := &apipb.TasksCount{
		Count: int32(count),
		Now:   timestamppb.New(clock.Now(ctx)),
	}
	respToCache, err := proto.Marshal(tc)
	if err != nil {
		logging.Errorf(ctx, "Error marshaling TasksCount: %s", err)
		return nil, status.Error(codes.Internal, "Internal Error")
	}
	// Save the response in the cache with a 10 minute expiration
	err = cache.Set(ctx, cacheKey, respToCache, CountTasksCacheTTLSecs*time.Second)
	if err != nil {
		logging.Errorf(ctx, "Error setting cache: %s", err)
		return nil, status.Errorf(codes.Internal, "error setting cache")
	}
	return tc, nil
}

// CountTasks returns the latest task count for the given request.
func (srv *TasksServer) CountTasks(ctx context.Context, req *apipb.TasksCountRequest) (*apipb.TasksCount, error) {
	if req.Start == nil {
		return nil, status.Errorf(codes.InvalidArgument, "start (as epoch) is required")
	}
	cache := caching.GlobalCache(ctx, "count-tasks")
	if cache == nil {
		logging.Infof(ctx, "global cache is not found with namespace: count-tasks")
		return nil, status.Errorf(codes.Internal, "cache store not found")
	}

	// ACL Check
	// If the caller has global permission, they can access all tasks
	// Otherwise, they are required to provide a pool dimension to check ACL.
	var res acls.CheckResult
	state := State(ctx)
	if pools := getPoolsFromTags(req.Tags); len(pools) != 0 {
		res = state.ACL.CheckAllPoolsPerm(ctx, pools, acls.PermPoolsListTasks)
	} else {
		res = state.ACL.CheckServerPerm(ctx, acls.PermPoolsListTasks)
	}
	if !res.Permitted {
		return nil, res.ToGrpcErr()
	}
	return getTaskCountFromCache(ctx, req, cache)
}
