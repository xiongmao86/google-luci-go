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

package rpc

import (
	"context"
	"strings"

	"google.golang.org/genproto/googleapis/api/annotations"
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
	cbfb := proto.GetExtension(field.Options().(*descriptorpb.FieldOptions), pb.E_SetBuilderHealthFieldOption).(*pb.SetBuilderHealthFieldOption)
	switch cbfb.FieldBehavior {
	case annotations.FieldBehavior_OUTPUT_ONLY:
		msg.Clear(field)
		return protowalk.ResultData{Message: "cleared OUTPUT_ONLY field"}, true
	case annotations.FieldBehavior_REQUIRED:
		return protowalk.ResultData{Message: "required", IsErr: true}, true
	default:
		panic("unsupported field behavior")
	}
}

func init() {
	protowalk.RegisterFieldProcessor(&SetBuilderHealthChecker{}, func(field protoreflect.FieldDescriptor) protowalk.ProcessAttr {
		if fo := field.Options().(*descriptorpb.FieldOptions); fo != nil {
			if cbfb := proto.GetExtension(fo, pb.E_SetBuilderHealthFieldOption).(*pb.SetBuilderHealthFieldOption); cbfb != nil {
				switch cbfb.FieldBehavior {
				case annotations.FieldBehavior_OUTPUT_ONLY:
					return protowalk.ProcessIfSet
				case annotations.FieldBehavior_REQUIRED:
					return protowalk.ProcessIfUnset
				default:
					panic("unsupported field behavior")
				}
			}
		}
		return protowalk.ProcessNever
	})
}

// validateRequest validates if the given request is valid or not.
func validateRequest(ctx context.Context, req *pb.SetBuilderHealthRequest) error {
	if procRes := protowalk.Fields(req, &protowalk.DeprecatedProcessor{}, &protowalk.OutputOnlyProcessor{}, &protowalk.RequiredProcessor{}, &SetBuilderHealthChecker{}); procRes != nil {
		if resStrs := procRes.Strings(); len(resStrs) > 0 {
			logging.Infof(ctx, strings.Join(resStrs, ". "))
		}
		if err := procRes.Err(); err != nil {
			return err
		}
	}
	var err error
	for _, msg := range req.Health {
		if err := perm.HasInBuilder(ctx, bbperms.BuildersSetHealth, msg.Id); err != nil {
			return err
		}
		if msg.Health.GetHealthScore() < 0 || msg.Health.GetHealthScore() > 10 {
			err = errors.Join(err, errors.Reason("HealthScore should be between 0 and 10").Err())
		}
	}
	return err
}

// updateEntity performs a read operation on the builder datastore model, updates
// the metadata, then saves the builder back to datastore.
func updateEntity(ctx context.Context, bldr *pb.SetBuilderHealthRequest_BuilderHealth) error {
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
		toSave := []any{builder}
		return datastore.Put(ctx, toSave)
	}, nil)
	return txErr
}

// SetBuilderHealth implements pb.Builds.SetBuilderHealth.
func (*Builds) SetBuilderHealth(ctx context.Context, req *pb.SetBuilderHealthRequest) (*emptypb.Empty, error) {
	if err := validateRequest(ctx, req); err != nil {
		return nil, appstatus.Errorf(codes.InvalidArgument, "%s", err.Error())
	}
	var errs error
	for _, msg := range req.Health {
		errs = errors.Join(errs, updateEntity(ctx, msg))
	}
	if errs != nil {
		return nil, errs
	}
	return &emptypb.Empty{}, nil
}
