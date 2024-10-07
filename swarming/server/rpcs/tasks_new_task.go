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

package rpcs

import (
	"bytes"
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/logging"
	apipb "go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/model"
)

const maxSecretBytesLength = 20 * 1024

// NewTask implements the corresponding RPC method.
func (srv *TasksServer) NewTask(ctx context.Context, req *apipb.NewTaskRequest) (*apipb.TaskRequestMetadataResponse, error) {
	tr, err := toTaskRequest(ctx, req)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err)
	}
	return nil, status.Errorf(codes.Unimplemented, "not implemented yet")
}

func validateNewTaskRequest(req *apipb.NewTaskRequest) error {
	if req.GetProperties() != nil {
		logging.Errorf(ctx, "")
		return status.Error(codes.InvalidArgument, "Properties is deprecated")
	}
	if req.GetExpirationSecs() != 0 {
		return status.Error(codes.InvalidArgument, "ExpirationSecs is deprecated")
	}

	var sb []bype
	for i, s := range tempReq.GetTaskSlices() {
		currentSBLen := len(s.Properties.GetSecretBytes())
		if len(currentSB) > maxSecretBytesLength {
			return status.Errorf(
				codes.InvalidArgument,
				"SecretBytes has size %d, exceeding limit %d", len(s.Properties.SecretBytes), maxSecretBytesLength)
		}
		if len(sb) > 0 && currentSBLen > 0 && !bytes.Equal(sb, currentSB) {
			return status.Error(codes.InvalidArgument, "When using secret_bytes multiple times, all values must match")
		}
		if len(sb) == 0 && len(currentSB) > 0 {
			sb = currentSB
		}
	}
}

func logNewRequest(ctx context.Context, req *apipb.NewTaskRequest) {
	tempReq := *req
	for _, slice := range tempReq.TaskSlices {
	}
}

type taskRequest struct {
	request       *model.TaskRequest
	secretBytes   *model.SecretBytes
	templateApply apipb.NewTaskRequest_PoolTaskTemplateField
}

// toTaskRequest converts NewTaskRequest to taskRequest.
//
// It also validates the request during the conversion.
func toTaskRequest(ctx context.Context, req *apipb.NewTaskRequest) (*taskRequest, error) {

}
