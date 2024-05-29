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

	"go.chromium.org/luci/common/data/strpair"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/tsmon/metric"

	"go.chromium.org/luci/buildbucket/appengine/common/buildcel"
	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"
)

func getCustomMetricsByBase(ctx context.Context, base pb.CustomBuildMetricBase) map[string]*CustomMetric {
	v2Custom := getCustomMetrics(ctx)
	if len(v2Custom[base]) == 0 {
		return nil
	}

	cms := make(map[string]*CustomMetric, len(v2Custom[base]))
	for name, cm := range v2Custom[base] {
		if !cm.Disabled {
			cms[name] = cm
		}
	}
	return cms
}

// getBuildCustomMetrics returns the custom metrics with base that b should report to.
//
// It returns a map of strings with the keys being the custom metric names, and
// values being each metric's fields.
func getBuildCustomMetrics(ctx context.Context, b *model.Build, base pb.CustomBuildMetricBase, possible map[string]*CustomMetric) map[string]map[string]string {
	toReport := make([]*pb.BuilderConfig_CustomBuildMetric, 0)
	for _, cm := range b.CustomMetrics {
		if cm.Base == base {
			if _, ok := possible[cm.Metric.Name]; ok {
				toReport = append(toReport, cm.Metric)
			}
		}
	}
	if len(toReport) == 0 {
		return nil
	}
	// Get build details.
	m, err := model.NewBuildMask("", nil, &pb.BuildMask{AllFields: true})
	if err != nil {
		logging.Errorf(ctx, "failed to create build mask for all fields: %s", err)
		return nil
	}
	build, err := b.ToProto(ctx, m, func(b *pb.Build) error { return nil })
	if err != nil {
		logging.Errorf(ctx, "failed to get details for build %d: %s", b.ID, err)
		return nil
	}

	res := make(map[string]map[string]string)
	for _, cmp := range toReport {
		// Check if b fulfills the predicates.
		bbc, err := buildcel.NewBool(cmp.Predicates)
		if err != nil {
			logging.Errorf(ctx, "failed to build bool cel for custom metric %s: %s", cmp.Name, err)
			continue
		}
		matched, err := bbc.Eval(build)
		if err != nil {
			logging.Errorf(ctx, "failed to evaluate build %d: %s", b.ID, err)
			continue
		}
		if !matched {
			continue
		}

		// Get metric fields.
		fbc, err := buildcel.NewStringMap(cmp.Fields)
		if err != nil {
			logging.Errorf(ctx, "failed to build stringmap cel for custom metric %s: %s", cmp.Name, err)
			continue
		}
		fieldMap, err := fbc.Eval(build)
		if err != nil {
			logging.Errorf(ctx, "failed to evaluate build %d: %s", b.ID, err)
			continue
		}
		res[cmp.Name] = fieldMap
	}
	return res
}

func getFields(fieldKeys []string, fieldMap map[string]string) ([]any, error) {
	fields := make([]any, len(fieldKeys))
	var ok bool
	for i, fk := range fieldKeys {
		if fields[i], ok = fieldMap[fk]; !ok {
			return nil, errors.Reason("missing field %s", fk).Err()
		}
	}
	return fields, nil
}

// counterCMAdd handles add by 1 for a Counter metric.
func counterCMAdd(ctx context.Context, b *model.Build, base pb.CustomBuildMetricBase) {
	counterCMs := getCustomMetricsByBase(ctx, base)
	if len(counterCMs) == 0 {
		return
	}

	metricFields := getBuildCustomMetrics(ctx, b, base, counterCMs)
	for name, fieldMap := range metricFields {
		cm, ok := counterCMs[name]
		if !ok {
			// Should not happen.
			continue
		}
		counterCM, ok := cm.Metric.(metric.Counter)
		if !ok {
			logging.Errorf(ctx, "metric %s is not a Counter metric", name)
			continue
		}
		fields, err := getFields(cm.Fields, fieldMap)
		if err != nil {
			logging.Errorf(ctx, "failed to generate fields of metric %s for build %d: %s", name, b.ID, err)
			continue
		}
		counterCM.Add(ctx, 1, fields...)
	}
}

// BuildCreated updates metrics for a build creation event.
func BuildCreated(ctx context.Context, b *model.Build) {
	bpb := b.Proto.Builder

	// v1
	ua := ""
	for _, tag := range b.Tags {
		if k, v := strpair.Parse(tag); k == "user_agent" {
			ua = v
			break
		}
	}
	V1.BuildCountCreated.Add(ctx, 1, legacyBucketName(bpb.Project, bpb.Bucket), bpb.Builder, ua)

	// V2
	ctx = WithBuilder(ctx, bpb.Project, bpb.Bucket, bpb.Builder)
	V2.BuildCountCreated.Add(ctx, 1, b.ExperimentsString())

	// Custom Metrics
	counterCMAdd(ctx, b, pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CREATED)
}

// BuildStarted updates metrics for a build start event.
func BuildStarted(ctx context.Context, b *model.Build) {
	bp, bpb := b.Proto, b.Proto.Builder
	var schD float64

	// v1
	legacyBucket := legacyBucketName(bpb.Project, bpb.Bucket)
	V1.BuildCountStarted.Add(ctx, 1, legacyBucket, bpb.Builder, bp.Canary)
	if bp.StartTime != nil {
		schD = bp.StartTime.AsTime().Sub(b.CreateTime).Seconds()
		V1.BuildDurationScheduling.Add(ctx, schD, legacyBucket, bpb.Builder, "", "", "", bp.Canary)
	}

	// v2
	ctx = WithBuilder(ctx, bpb.Project, bpb.Bucket, bpb.Builder)
	exps := b.ExperimentsString()
	V2.BuildCountStarted.Add(ctx, 1, exps)
	if bp.StartTime != nil {
		V2.BuildDurationScheduling.Add(ctx, schD, exps)
	}

	// Custom Metrics
	counterCMAdd(ctx, b, pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_STARTED)
}

// BuildCompleted updates metrics for a build completion event.
func BuildCompleted(ctx context.Context, b *model.Build) {
	bp, bpb := b.Proto, b.Proto.Builder
	cycleD := bp.EndTime.AsTime().Sub(b.CreateTime).Seconds()
	var runD float64

	// v1
	legacyBucket := legacyBucketName(bpb.Project, bpb.Bucket)
	_, reason, failReason, cancelReason := getLegacyMetricFields(b)
	V1.BuildCountCompleted.Add(
		ctx, 1, legacyBucket, bpb.Builder,
		reason, failReason, cancelReason, bp.Canary)
	V1.BuildDurationCycle.Add(
		ctx, cycleD, legacyBucket, bpb.Builder,
		reason, failReason, cancelReason, bp.Canary)
	if bp.StartTime != nil {
		runD = bp.EndTime.AsTime().Sub(bp.StartTime.AsTime()).Seconds()
		V1.BuildDurationRun.Add(
			ctx, runD, legacyBucket, bpb.Builder,
			reason, failReason, cancelReason, bp.Canary)
	}

	// v2
	ctx = WithBuilder(ctx, bpb.Project, bpb.Bucket, bpb.Builder)
	exps := b.ExperimentsString()
	status := pb.Status_name[int32(b.Status)]
	V2.BuildCountCompleted.Add(ctx, 1, status, exps)
	V2.BuildDurationCycle.Add(ctx, cycleD, status, exps)
	if b.Proto.StartTime != nil {
		V2.BuildDurationRun.Add(ctx, runD, status, exps)
	}

	// Custom Metrics
	counterCMAdd(ctx, b, pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_COMPLETED)
}

// ExpiredLeaseReset updates metrics for an expired lease reset.
func ExpiredLeaseReset(ctx context.Context, b *model.Build) {
	legacyBucket := legacyBucketName(b.Proto.Builder.Project, b.Proto.Builder.Bucket)
	status, _, _, _ := getLegacyMetricFields(b)
	V1.ExpiredLeaseReset.Add(ctx, 1, legacyBucket, b.Proto.Builder.Builder, status)
}
