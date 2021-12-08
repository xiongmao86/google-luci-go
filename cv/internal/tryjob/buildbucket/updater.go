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

package buildbucket

import (
	"context"
	"net/http"

	structpb "github.com/golang/protobuf/ptypes/struct"
	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/proto/structmask"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/grpc/prpc"
	"go.chromium.org/luci/server/auth"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"go.chromium.org/luci/cv/api/recipe/v1"
	"go.chromium.org/luci/cv/internal/tryjob"
)

type Updater struct{}

func (u *Updater) Kind() string {
	return "buildbucket"
}

var tryjobBuildMask = &bbpb.BuildMask{
	Fields: &fieldmaskpb.FieldMask{
		Paths: []string{"id", "status", "output.properties", "create_time", "update_time"},
	},
	OutputProperties: []*structmask.StructMask{{
		Path: []string{"$recipe_engine/cq/output"}},
	},
}

// Update retrieves the buildbucket build corresponding to the given Tryjob,
// parses its output and returns its current Status and Result.
//
// It does not modify the given Tryjob.
func (u *Updater) Update(ctx context.Context, saved *tryjob.Tryjob) (tryjob.Status, *tryjob.Result, error) {
	host, buildID, err := saved.ExternalID.ParseBuildbucketID()
	if err != nil {
		return 0, nil, err
	}
	bbClient, err := newClient(ctx, host)
	if err != nil {
		return 0, nil, err
	}
	// What mask do we need to use here?
	build, err := bbClient.GetBuild(ctx, &bbpb.GetBuildRequest{Id: buildID, Mask: tryjobBuildMask})
	if err != nil {
		return 0, nil, err
	}
	return toTryjobStatusAndResult(build)
}

func parseProperties(props *structpb.Struct) (*recipe.Output, error) {
	outputVal, ok := props.GetFields()["$recipe_engine/cq/output"]
	if !ok {
		return nil, nil
	}

	parsedOutput, err := protojson.Marshal(outputVal)
	if err != nil {
		return nil, err
	}

	ret := &recipe.Output{}
	if err := protojson.Unmarshal(parsedOutput, ret); err != nil {
		return nil, err
	}
	return ret, nil
}

func toTryjobStatusAndResult(b *bbpb.Build) (s tryjob.Status, r *tryjob.Result, err error) {
	s = tryjob.Status_STATUS_UNSPECIFIED
	r = &tryjob.Result{
		CreateTime: b.CreateTime,
		UpdateTime: b.UpdateTime,
		Backend: &tryjob.Result_Buildbucket_{
			Buildbucket: &tryjob.Result_Buildbucket{
				Id:     b.Id,
				Status: b.Status,
			},
		},
	}
	r.Output, err = parseProperties(b.Output.Properties)
	if err != nil {
		r = nil
		return
	}
	switch b.Status {
	case bbpb.Status_FAILURE:
		s = tryjob.Status_ENDED
		r.Status = tryjob.Result_FAILED_PERMANENTLY
	case bbpb.Status_INFRA_FAILURE:
		s = tryjob.Status_ENDED
		r.Status = tryjob.Result_FAILED_TRANSIENTLY
	case bbpb.Status_CANCELED:
		s = tryjob.Status_ENDED
		r.Status = tryjob.Result_CANCELLED
	case bbpb.Status_SUCCESS:
		s = tryjob.Status_ENDED
		r.Status = tryjob.Result_SUCCEEDED
	case bbpb.Status_STARTED, bbpb.Status_SCHEDULED:
		s = tryjob.Status_TRIGGERED
		r.Status = tryjob.Result_UNKNOWN
	default:
		err = errors.Reason("unexpected buildbucket status %q", b.Status.String()).Tag(transient.Tag).Err()
	}
	return
}

func newClient(ctx context.Context, host string) (bbpb.BuildsClient, error) {
	rt, err := auth.GetRPCTransport(ctx, auth.AsProject)
	if err != nil {
		return nil, err
	}
	return bbpb.NewBuildsPRPCClient(&prpc.Client{
		C:    &http.Client{Transport: rt},
		Host: host,
	}), nil
}
