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

package rpc

import (
	"context"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/proto/protowalk"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/buildbucket/appengine/internal/perm"
	"go.chromium.org/luci/buildbucket/appengine/model"
	"go.chromium.org/luci/buildbucket/bbperms"
	pb "go.chromium.org/luci/buildbucket/proto"
)

type SetBuilderHealthChecker struct{}

var _ protowalk.FieldProcessor = (*SetBuilderHealthChecker)(nil)

func (*SetBuilderHealthChecker) Process(field protoreflect.FieldDescriptor, msg protoreflect.Message) (data protowalk.ResultData, applied bool) {
	return protowalk.ResultData{Message: "required", IsErr: true}, true
}

func init() {
	protowalk.RegisterFieldProcessor(&SetBuilderHealthChecker{}, func(field protoreflect.FieldDescriptor) protowalk.ProcessAttr {
		if fo := field.Options().(*descriptorpb.FieldOptions); fo != nil {
			required := proto.GetExtension(fo, pb.E_RequiredByRpc).([]string)
			for _, r := range required {
				if r == "SetBuilderHealth" {
					return protowalk.ProcessIfUnset
				}
			}
		}
		return protowalk.ProcessNever
	})
}

// validateRequest validates if the given request is valid or not. It also modifies
// errs to add any new errors that arise from the request validation.
func validateRequest(ctx context.Context, req *pb.SetBuilderHealthRequest, errs map[int]error) error {
	if procRes := protowalk.Fields(req, &protowalk.RequiredProcessor{}, &SetBuilderHealthChecker{}); procRes != nil {
		if resStrs := procRes.Strings(); len(resStrs) > 0 {
			logging.Infof(ctx, strings.Join(resStrs, ". "))
		}
		if err := procRes.Err(); err != nil {
			return err
		}
	}
	for i, msg := range req.Health {
		if msg.Health.GetHealthScore() < 0 || msg.Health.GetHealthScore() > 10 {
			errs[i] = errors.Join(errs[i], errors.Annotate(
				errors.Reason("HealthScore should be between 0 and 10").Err(),
				"Builder: %s/%s/%s", msg.Id.Project, msg.Id.Bucket, msg.Id.Builder,
			).Err())
		}
	}
	return nil
}

// updateBuilderEntityWithHealth performs a read operation on the builder datastore model, updates
// the metadata, then saves the builder back to datastore.
func updateBuilderEntityWithHealth(ctx context.Context, bldr *pb.SetBuilderHealthRequest_BuilderHealth) error {
	bktKey := model.BucketKey(ctx, bldr.Id.Project, bldr.Id.Bucket)
	builder := &model.Builder{
		ID:     bldr.Id.Builder,
		Parent: bktKey,
	}
	txErr := datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		err := datastore.Get(ctx, builder)
		if err != nil {
			if _, isAppStatusErr := appstatus.Get(err); isAppStatusErr {
				return err
			}
			return appstatus.Errorf(codes.Internal, "failed to get builder %s: %s", bldr.Id.Builder, err)
		}
		bldr.Health.DataLinks = builder.Config.GetBuilderHealthMetricsLinks().GetDataLinks()
		bldr.Health.DocLinks = builder.Config.GetBuilderHealthMetricsLinks().GetDocLinks()
		bldr.Health.ReportedTime = timestamppb.Now()
		bldr.Health.Reporter = auth.CurrentIdentity(ctx).Value()
		if builder.Metadata != nil {
			builder.Metadata.Health = bldr.Health
		} else {
			builder.Metadata = &pb.BuilderMetadata{
				Health: bldr.Health,
			}
		}
		return datastore.Put(ctx, builder)
	}, nil)
	return txErr
}

// SetBuilderHealth implements pb.Builds.SetBuilderHealth.
func (*Builders) SetBuilderHealth(ctx context.Context, req *pb.SetBuilderHealthRequest) (*pb.SetBuilderHealthResponse, error) {
	errs := map[int]error{}
	resp := &pb.SetBuilderHealthResponse{}
	if len(req.GetHealth()) == 0 {
		return resp, nil
	}
	resp.Responses = make([]*pb.SetBuilderHealthResponse_Response, len(req.Health))
	// Only want to store health for builders that the requestor has permission
	// to store health for.
	buildersToStore := map[int]*pb.SetBuilderHealthRequest_BuilderHealth{}
	for i, msg := range req.Health {
		err := perm.HasInBuilder(ctx, bbperms.BuildersSetHealth, msg.Id)
		if err != nil {
			errs[i] = err
		} else {
			buildersToStore[i] = msg
		}
	}
	// Returning early if there are no builders that the user is allowed to update.
	if len(buildersToStore) == 0 {
		return nil, appstatus.Errorf(codes.PermissionDenied, "User doesn't have permission to modify any of the builders provided.")
	}

	if err := validateRequest(ctx, req, errs); err != nil {
		return nil, appstatus.Errorf(codes.InvalidArgument, "%s", err.Error())
	}
	for i, msg := range req.Health {
		if errs[i] == nil && buildersToStore[i] != nil {
			if err := updateBuilderEntityWithHealth(ctx, msg); err != nil {
				errs[i] = errors.Join(errs[i], err)
			}
		}
	}
	// Place errs into resp; otherwise use empty proto
	for i, err := range errs {
		if errs[i] != nil {
			resp.Responses[i] = &pb.SetBuilderHealthResponse_Response{
				Response: &pb.SetBuilderHealthResponse_Response_Error{
					Error: &status.Status{
						Code:    int32(codes.Internal),
						Message: err.Error(),
					},
				},
			}
		} else {
			resp.Responses[i] = &pb.SetBuilderHealthResponse_Response{
				Response: &pb.SetBuilderHealthResponse_Response_Result{
					Result: &emptypb.Empty{},
				},
			}
		}
	}
	return resp, nil
}
