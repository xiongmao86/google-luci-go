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
	"fmt"
	"hash/fnv"
	"reflect"

	"go.chromium.org/luci/common/tsmon/target"
	tsmonpb "go.chromium.org/luci/common/tsmon/ts_mon_proto"
	"go.chromium.org/luci/common/tsmon/types"
	"go.chromium.org/luci/server"
)

// builder is a metric target that represents a LUCI builder.
type builder struct {
	Project string
	Bucket  string
	Builder string

	ServiceName string
	JobName     string
	InstanceID  string
}

// Clone returns a deep copy.
func (b *builder) Clone() types.Target {
	clone := *b
	return &clone
}

// Type returns the metric type identification.
func (b *builder) Type() types.TargetType {
	return types.TargetType{Name: "buildbucket.Builder", Type: reflect.TypeOf(&builder{})}
}

// Hash computes a hash of the builder object.
func (b *builder) Hash() uint64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s\n%s\n%s\n%s\n%s\n",
		b.Project,
		b.Bucket,
		b.Builder,
		b.ServiceName,
		b.JobName,
	)
	return h.Sum64()
}

// PopulateProto populates root labels into the proto for the target fields.
func (b *builder) PopulateProto(d *tsmonpb.MetricsCollection) {
	d.RootLabels = []*tsmonpb.MetricsCollection_RootLabels{
		target.RootLabel("project", b.Project),
		target.RootLabel("bucket", b.Bucket),
		target.RootLabel("builder", b.Builder),

		target.RootLabel("service_name", b.ServiceName),
		target.RootLabel("job_name", b.JobName),
		target.RootLabel("instance_id", b.InstanceID),
	}
}

// ReportBuilderMetrics computes and reports Builder metrics.
func ReportBuilderMetrics(ctx context.Context, opts *server.Options) error {
	tctx := target.Set(ctx, &builder{
		Project: "chromium",
		Bucket:  "ci",
		Builder: "mac-test",

		ServiceName: opts.TsMonServiceName,
		JobName:     opts.TsMonJobName,
		InstanceID:  opts.Hostname,
	})
	V2.BuilderPresence.Set(tctx, true)
	return nil
}
