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

	"go.chromium.org/luci/buildbucket/appengine/model"
	"go.chromium.org/luci/common/logging"
	tsmoncommon "go.chromium.org/luci/common/tsmon"
	"go.chromium.org/luci/common/tsmon/target"
	tsmonpb "go.chromium.org/luci/common/tsmon/ts_mon_proto"
	"go.chromium.org/luci/common/tsmon/types"
	"go.chromium.org/luci/gae/service/datastore"
)

// Builder is a metric target that represents a LUCI Builder.
type Builder struct {
	Project string
	Bucket  string
	Builder string

	ServiceName string
	JobName     string
	InstanceID  string
}

// Clone returns a deep copy.
func (b *Builder) Clone() types.Target {
	clone := *b
	return &clone
}

// Type returns the metric type identification.
func (b *Builder) Type() types.TargetType {
	return types.TargetType{Name: "buildbucket.Builder", Type: reflect.TypeOf(&Builder{})}
}

// Hash computes a hash of the Builder object.
func (b *Builder) Hash() uint64 {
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
func (b *Builder) PopulateProto(d *tsmonpb.MetricsCollection) {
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
func ReportBuilderMetrics(ctx context.Context, sn, jn, insID string) error {
	var bks []*datastore.Key
	if err := datastore.GetAll(ctx, datastore.NewQuery(model.BuilderKind), &bks); err != nil {
		return err
	}
	logging.Infof(ctx, "Computing metrics for %d builders", len(bks))

	// Reset the metric so that removed builders stop being reported.
	tsmoncommon.GetState(ctx).Store().Reset(ctx, V2.BuilderPresence)
	for _, bk := range bks {
		tctx := target.Set(ctx, &Builder{
			Project: bk.Parent().Parent().StringID(),
			Bucket:  bk.Parent().StringID(),
			Builder: bk.StringID(),

			ServiceName: sn,
			JobName:     jn,
			InstanceID:  insID,
		})
		V2.BuilderPresence.Set(tctx, true)
	}
	return nil
}
