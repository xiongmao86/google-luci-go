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
	"go.chromium.org/luci/common/logging"

	"go.chromium.org/luci/buildbucket/appengine/common/buildcel"
	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"
)

func getCustomMetricsByBase(cms *CustomMetrics, base pb.CustomBuildMetricBase) map[string]CustomMetric {
	cms.m.RLock()
	defer cms.m.RUnlock()

	v2Custom := cms.metrics
	if len(v2Custom) == 0 || len(v2Custom[base]) == 0 {
		return nil
	}

	metrics := make(map[string]CustomMetric, len(v2Custom[base]))
	for name, cm := range v2Custom[base] {
		if !cm.isDisabled() {
			metrics[name] = cm
		}
	}
	return metrics
}

// getBuildCustomMetrics returns the custom metrics with base that b should report to.
//
// It returns a map of strings with the keys being the custom metric names, and
// values being each metric's fields.
func getBuildCustomMetrics(ctx context.Context, b *model.Build, base pb.CustomBuildMetricBase, possible map[string]CustomMetric) map[string]map[string]string {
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
		matched, err := buildcel.BoolEval(build, cmp.Predicates)
		if err != nil {
			logging.Errorf(ctx, "failed to evaluate build %d with predicates: %s", b.ID, err)
			continue
		}
		if !matched {
			continue
		}

		// Get metric fields.
		fieldMap, err := buildcel.StringMapEval(build, cmp.Fields)
		if err != nil {
			logging.Errorf(ctx, "failed to evaluate build %d with fields: %s", b.ID, err)
			continue
		}
		res[cmp.Name] = fieldMap
	}
	return res
}

// reportToCustomMetrics report b's metric with base.
func reportToCustomMetrics(ctx context.Context, b *model.Build, base pb.CustomBuildMetricBase, value any) {
	cms := getCustomMetrics(ctx)
	if cms == nil {
		return
	}

	metrics := getCustomMetricsByBase(cms, base)
	if len(metrics) == 0 {
		return
	}

	metricFields := getBuildCustomMetrics(ctx, b, base, metrics)
	for name, fieldMap := range metricFields {
		cms.Report(ctx, &Report{
			Base:     base,
			Name:     name,
			FieldMap: fieldMap,
			Value:    value,
		})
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
	exps := b.ExperimentsString()
	ctx = WithBuilder(ctx, bpb.Project, bpb.Bucket, bpb.Builder)
	V2.BuildCountCreated.Add(ctx, 1, exps)

	// Custom Metrics
	reportToCustomMetrics(ctx, b, pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CREATED, int64(1))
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
	reportToCustomMetrics(ctx, b, pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_STARTED, int64(1))
	if bp.StartTime != nil {
		reportToCustomMetrics(ctx, b, pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_SCHEDULING_DURATIONS, schD)
	}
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
	reportToCustomMetrics(ctx, b, pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_COMPLETED, int64(1))
	reportToCustomMetrics(ctx, b, pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CYCLE_DURATIONS, cycleD)
	if b.Proto.StartTime != nil {
		reportToCustomMetrics(ctx, b, pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_RUN_DURATIONS, runD)
	}
}

// ExpiredLeaseReset updates metrics for an expired lease reset.
func ExpiredLeaseReset(ctx context.Context, b *model.Build) {
	legacyBucket := legacyBucketName(b.Proto.Builder.Project, b.Proto.Builder.Bucket)
	status, _, _, _ := getLegacyMetricFields(b)
	V1.ExpiredLeaseReset.Add(ctx, 1, legacyBucket, b.Proto.Builder.Builder, status)
}
