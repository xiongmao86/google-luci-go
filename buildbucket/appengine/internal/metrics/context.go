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

package metrics

import (
	"context"

	"go.chromium.org/luci/common/tsmon/target"
)

var (
	luciService  = "SERVICE_UNSPECIFIED"
	luciJob      = "JOB_UNSPECIFIED"
	luciInstance = "INSTANCE_ID_UNSPECIFIED"
)

// WithBuilder returns a context for a Builder target with the given info.
//
// This uses the service info, set by SetServiceInfo. Use SetServiceInfo
// with the service info during the initialization.
func WithBuilder(ctx context.Context, project, bucket, builder string) context.Context {
	return target.Set(ctx, &Builder{
		Project: project,
		Bucket:  bucket,
		Builder: builder,

		ServiceName: luciService,
		JobName:     luciJob,
		InstanceID:  luciInstance,
	})
}

// SetServiceInfo sets the service info to be set in the Builder target.
func SetServiceInfo(service, job, instance string) {
	luciService, luciJob, luciInstance = service, job, instance
}
