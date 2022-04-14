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

package model

import (
	"context"
	"fmt"

	"go.chromium.org/luci/auth_service/api/taskspb"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/info"
	"go.chromium.org/luci/server/tq"
	"google.golang.org/protobuf/reflect/protoreflect"

	_ "go.chromium.org/luci/server/tq/txn/datastore"
)

func init() {
	tq.RegisterTaskClass(tq.TaskClass{
		ID:        "process-change-task",
		Prototype: (*taskspb.ProcessChangeTask)(nil),
		Kind:      tq.Transactional,
		Queue:     "process-auth-db-change",
		Handler: func(ctx context.Context, payload protoreflect.ProtoMessage) error {
			task := payload.(*taskspb.ProcessChangeTask)
			logging.Infof(ctx, "got revision %d", task.AuthDbRev)
			return handleTask(ctx, payload.(*taskspb.ProcessChangeTask))
		},
		Custom: func(ctx context.Context, payload protoreflect.ProtoMessage) (*tq.CustomPayload, error) {
			task := payload.(*taskspb.ProcessChangeTask)
			hostname, err := info.ModuleHostname(ctx, "backend", "", "")
			if err != nil {
				return nil, errors.Annotate(err, "issue while resolving appengine hostname").Err()
			}

			return &tq.CustomPayload{
				Method:      "POST",
				RelativeURI: fmt.Sprintf("/internal/auth/taskqueue/process-change/%d", task.AuthDbRev),
				Meta:        map[string]string{"Host": hostname},
			}, nil
		},
	})
}
