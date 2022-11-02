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

package tasks

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/buildbucket/appengine/internal/clients"
	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"
)

func computeRequestId(hostname string) uuid.UUID {
	// RequestId = current timestamp + GAE Hostname (which is random)
	timpestamp := time.Now().Unix()
	input_str := strconv.FormatInt(timpestamp, 10) + hostname
	id := uuid.NewSHA1(uuid.Nil, []byte(input_str))
	return id
}

func computeBackendNewTaskReq(ctx context.Context, build *model.Build) (*pb.RunTaskRequest, error) {
	backend := build.Proto.GetInfra().GetBackend()
	if backend == nil {
		return nil, errors.New("build.Proto.Infra.Backend isn't set")
	}

	reqId := computeRequestId(build.Proto.Infra.Buildbucket.Hostname)

	taskReq := &pb.RunTaskRequest{
		Target:        backend.Task.Id.Target,
		RequestId:     reqId.String(),
		BuildId:       strconv.FormatInt(build.Proto.Id, 10),
		Realm:         build.Realm(),
		BackendConfig: backend.Config,
	}
	return taskReq, nil
}

// CreateBackendTask creates a backend task for the build.
func CreateBackendTask(ctx context.Context, build *model.Build, swarm clients.SwarmingClient) error {
	// backendClient := pb.NewTaskBackendClient()
	_, err := computeBackendNewTaskReq(ctx, build)
	if err != nil {
		return tq.Fatal.Apply(err)
	}

	return errors.Reason("Method not implemented").Err()
}
