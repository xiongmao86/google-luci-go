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

package bbfake

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/buildbucket/appengine/model"
	bbpb "go.chromium.org/luci/buildbucket/proto"
	bbutil "go.chromium.org/luci/buildbucket/protoutil"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"

	"go.chromium.org/luci/cv/internal/buildbucket"
)

type clientFactory struct {
	fake *Fake
}

// MakeClient implements buildbucket.ClientFactory.
func (factory clientFactory) MakeClient(ctx context.Context, host, luciProject string) (buildbucket.Client, error) {
	return &Client{
		fake:            factory.fake,
		luciProject:     luciProject,
		projectIdentity: identity.Identity(fmt.Sprintf("%s:%s", identity.Project, luciProject)),
		bbHost:          host,
	}, nil
}

// Client connects a Buildbucket Fake and scope to a certain LUCI Project +
// Buildbucket host.
type Client struct {
	fake            *Fake
	luciProject     string
	projectIdentity identity.Identity
	bbHost          string
}

// GetBuild implements buildbucket.Client.
func (c *Client) GetBuild(ctx context.Context, in *bbpb.GetBuildRequest, opts ...grpc.CallOption) (*bbpb.Build, error) {
	if in.GetBuilder() != nil || in.GetBuildNumber() != 0 {
		return nil, status.Errorf(codes.Unimplemented, "GetBuild by builder+number is not supported")
	}
	c.fake.storeMu.RLock()
	defer c.fake.storeMu.RUnlock()
	build, err := c.getBuildLocked(ctx, in.GetId())
	if err != nil {
		return nil, err
	}
	return applyMask(build, in.GetMask())
}

func (c *Client) getBuildLocked(ctx context.Context, id int64) (*bbpb.Build, error) {
	if id == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "requested build id is 0")
	}
	for buildID, build := range c.fake.store {
		if buildID.host == c.bbHost && buildID.id == id {
			if !c.canAccessBuild(ctx, build) {
				break
			}
			return build, nil
		}
	}
	return nil, status.Errorf(codes.NotFound, "requested resource not found or %q does not have permission to view it", c.projectIdentity)
}

var supportedPredicates = stringset.NewFromSlice(
	"gerrit_changes",
	"include_experimental",
)

const defaultSearchPageSize = 5

// SearchBuilds implements buildbucket.Client.
//
// Support paging and the following predicates:
//  * gerrit_changes
//  * include_experimental
//
// Use `defaultSearchPageSize` if page size is not specified in the input.
func (c *Client) SearchBuilds(ctx context.Context, in *bbpb.SearchBuildsRequest, opts ...grpc.CallOption) (*bbpb.SearchBuildsResponse, error) {
	if in.GetPredicate() != nil {
		var notSupportedPredicates []string
		in.GetPredicate().ProtoReflect().Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
			if v.IsValid() && !supportedPredicates.Has(string(fd.Name())) {
				notSupportedPredicates = append(notSupportedPredicates, string(fd.Name()))
			}
			return true
		})
		if len(notSupportedPredicates) > 0 {
			return nil, status.Errorf(codes.InvalidArgument, "predicates [%s] are not supported", strings.Join(notSupportedPredicates, ", "))
		}
	}
	var lastReturnedBuildID int64
	if token := in.GetPageToken(); token != "" {
		var err error
		lastReturnedBuildID, err = strconv.ParseInt(token, 10, 64)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid token %q, expecting a build ID", token)
		}
	}
	c.fake.storeMu.RLock()
	candidates := make([]*bbpb.Build, 0, len(c.fake.store))
	for id, b := range c.fake.store {
		if id.host == c.bbHost {
			candidates = append(candidates, b)
		}
	}
	c.fake.storeMu.RUnlock()
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Id < candidates[j].Id
	})
	pageSize := in.GetPageSize()
	if pageSize == 0 {
		pageSize = defaultSearchPageSize
	}
	resBuilds := make([]*bbpb.Build, 0, pageSize)
	for _, b := range candidates {
		if c.shouldIncludeBuild(ctx, b, in.GetPredicate(), lastReturnedBuildID) {
			b, err := applyMask(b, in.GetMask())
			if err != nil {
				return nil, status.Error(codes.Internal, err.Error())
			}
			resBuilds = append(resBuilds, b)
			if len(resBuilds) == int(pageSize) {
				return &bbpb.SearchBuildsResponse{
					Builds:        resBuilds,
					NextPageToken: strconv.FormatInt(b.Id, 10),
				}, nil
			}
		}
	}
	return &bbpb.SearchBuildsResponse{Builds: resBuilds}, nil
}

func (c *Client) shouldIncludeBuild(ctx context.Context, b *bbpb.Build, pred *bbpb.BuildPredicate, lastReturnedBuildID int64) bool {
	switch {
	case b.GetId() <= lastReturnedBuildID:
		return false
	case !c.canAccessBuild(ctx, b):
		return false
	case !pred.GetIncludeExperimental() && b.GetInput().GetExperimental():
		return false
	case len(pred.GetGerritChanges()) > 0:
		gcs := stringset.New(len(b.GetInput().GetGerritChanges()))
		for _, gc := range b.GetInput().GetGerritChanges() {
			gcs.Add(fmt.Sprintf("%s/%s/%d/%d", gc.GetHost(), gc.GetProject(), gc.GetChange(), gc.GetPatchset()))
		}
		for _, gc := range pred.GetGerritChanges() {
			if !gcs.Has(fmt.Sprintf("%s/%s/%d/%d", gc.GetHost(), gc.GetProject(), gc.GetChange(), gc.GetPatchset())) {
				return false
			}
		}
	}
	return true
}

// CancelBuild implements buildbucket.Client.
func (c *Client) CancelBuild(ctx context.Context, in *bbpb.CancelBuildRequest, opts ...grpc.CallOption) (*bbpb.Build, error) {
	c.fake.storeMu.Lock()
	defer c.fake.storeMu.Unlock()
	switch build, err := c.getBuildLocked(ctx, in.GetId()); {
	case err != nil:
		return nil, err
	case bbutil.IsEnded(build.GetStatus()):
		return applyMask(build, in.GetMask())
	default:
		build.Status = bbpb.Status_CANCELED
		now := timestamppb.New(clock.Now(ctx).UTC())
		if build.GetStartTime() == nil {
			build.StartTime = now
		}
		build.EndTime = now
		build.SummaryMarkdown = in.GetSummaryMarkdown()
		return applyMask(build, in.GetMask())
	}
}

func (c *Client) scheduleBuild(ctx context.Context, in *bbpb.ScheduleBuildRequest) (*bbpb.Build, error) {
	return nil, status.Errorf(codes.Unimplemented, "not implemented yet")
}

// Batch implements buildbucket.Client.
//
// Supports:
//  * CancelBuild
//  * GetBuild
func (c *Client) Batch(ctx context.Context, in *bbpb.BatchRequest, opts ...grpc.CallOption) (*bbpb.BatchResponse, error) {
	responses := make([]*bbpb.BatchResponse_Response, len(in.GetRequests()))
	for i, req := range in.GetRequests() {
		res := &bbpb.BatchResponse_Response{}
		switch req.GetRequest().(type) {
		case *bbpb.BatchRequest_Request_CancelBuild:
			if b, err := c.CancelBuild(ctx, req.GetCancelBuild()); err != nil {
				res.Response = toBatchErrResponse(err)
			} else {
				res.Response = &bbpb.BatchResponse_Response_CancelBuild{
					CancelBuild: b,
				}
			}
		case *bbpb.BatchRequest_Request_GetBuild:
			if b, err := c.GetBuild(ctx, req.GetGetBuild()); err != nil {
				res.Response = toBatchErrResponse(err)
			} else {
				res.Response = &bbpb.BatchResponse_Response_GetBuild{
					GetBuild: b,
				}
			}
		case *bbpb.BatchRequest_Request_ScheduleBuild:
			if b, err := c.scheduleBuild(ctx, req.GetScheduleBuild()); err != nil {
				res.Response = toBatchErrResponse(err)
			} else {
				res.Response = &bbpb.BatchResponse_Response_ScheduleBuild{
					ScheduleBuild: b,
				}
			}
		default:
			return nil, status.Errorf(codes.Unimplemented, "received not supported batch request type: %T", req.GetRequest())
		}
		responses[i] = res
	}
	return &bbpb.BatchResponse{
		Responses: responses,
	}, nil
}

func (c *Client) canAccessBuild(ctx context.Context, build *bbpb.Build) bool {
	// TODO(yiwzhang): implement proper ACL
	return c.luciProject == build.GetBuilder().GetProject()
}

func applyMask(build *bbpb.Build, bm *bbpb.BuildMask) (*bbpb.Build, error) {
	mask, err := model.NewBuildMask("", nil, bm)
	if err != nil {
		return nil, errors.Annotate(err, "error while constructing BuildMask: %s", bm).Err()
	}
	ret := proto.Clone(build).(*bbpb.Build)
	if err := mask.Trim(ret); err != nil {
		return nil, errors.Annotate(err, "error while applying mask").Err()
	}
	return ret, nil
}

func toBatchErrResponse(err error) *bbpb.BatchResponse_Response_Error {
	return &bbpb.BatchResponse_Response_Error{
		Error: status.Convert(err).Proto(),
	}
}
