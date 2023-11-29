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

package tasks

import (
	"context"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/auth/realms"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/buildbucket/appengine/internal/clients"
	"go.chromium.org/luci/buildbucket/appengine/internal/config"

	pb "go.chromium.org/luci/buildbucket/proto"
)

func HandleCancelBackendTask(ctx context.Context, realm, target, taskID string) error {
	// Validate realm. No need to valdiate target and taskID since they were validated
	// before this funciton was called.
	if err := realms.ValidateRealmName(realm, realms.GlobalScope); err != nil {
		return tq.Fatal.Apply(err)
	}

	// Send the cancelation request
	globalCfg, err := config.GetSettingsCfg(ctx)
	if err != nil {
		return errors.Annotate(err, "could not get global settings config").Err()
	}
	project, _ := realms.Split(realm)
	backendClient, err := clients.NewBackendClient(ctx, project, target, globalCfg)
	if err != nil {
		return tq.Fatal.Apply(errors.Annotate(err, "failed to connect to backend service").Err())
	}
	_, err = backendClient.CancelTasks(ctx, &pb.CancelTasksRequest{
		TaskIds: []*pb.TaskID{
			&pb.TaskID{
				Id:     taskID,
				Target: target,
			},
		},
	})
	if err != nil {
		// Not applying fatal so that the task can retry.
		return errors.Annotate(err, "failed to cancel backend task").Err()
	}
	return nil
}
