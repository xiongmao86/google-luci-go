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
	"math"
	"sync"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/tsmon/distribution"
	"go.chromium.org/luci/common/tsmon/field"
	"go.chromium.org/luci/common/tsmon/metric"
	"go.chromium.org/luci/common/tsmon/types"

	bbmetrics "go.chromium.org/luci/buildbucket/metrics"
	pb "go.chromium.org/luci/buildbucket/proto"
)

var (
	// V2 is a collection of metric objects for V2 metrics.
	V2 = struct {
		BuildCount              metric.Int
		BuildCountCreated       metric.Counter
		BuildCountStarted       metric.Counter
		BuildCountCompleted     metric.Counter
		BuildDurationCycle      metric.CumulativeDistribution
		BuildDurationRun        metric.CumulativeDistribution
		BuildDurationScheduling metric.CumulativeDistribution
		BuilderPresence         metric.Bool
		ConsecutiveFailureCount metric.Int
		MaxAgeScheduled         metric.Float
	}{
		BuildCount: metric.NewIntWithTargetType(
			"buildbucket/v2/builds/count",
			(&bbmetrics.BuilderTarget{}).Type(),
			"Number of pending/running prod builds",
			nil,
			field.String("status"),
		),
		BuildCountCreated: metric.NewCounterWithTargetType(
			"buildbucket/v2/builds/created",
			(&bbmetrics.BuilderTarget{}).Type(),
			"Build creation",
			nil,
			field.String("experiments"),
		),
		BuildCountStarted: metric.NewCounterWithTargetType(
			"buildbucket/v2/builds/started",
			(&bbmetrics.BuilderTarget{}).Type(),
			"Build start",
			nil,
			field.String("experiments"),
		),
		BuildCountCompleted: metric.NewCounterWithTargetType(
			"buildbucket/v2/builds/completed",
			(&bbmetrics.BuilderTarget{}).Type(),
			"Build completion, including success, failure and cancellation",
			nil,
			field.String("status"),
			field.String("experiments"),
		),
		BuildDurationCycle: metric.NewCumulativeDistributionWithTargetType(
			"buildbucket/v2/builds/cycle_durations",
			(&bbmetrics.BuilderTarget{}).Type(),
			"Duration between build creation and completion",
			&types.MetricMetadata{Units: types.Seconds},
			// Bucketer for 1s..48h range
			//
			// python3 -c "print(((10**0.053)**100) / (60*60))"
			// 55.42395319358006
			distribution.GeometricBucketer(math.Pow(10, 0.053), 100),
			field.String("status"),
			field.String("experiments"),
		),
		BuildDurationRun: metric.NewCumulativeDistributionWithTargetType(
			"buildbucket/v2/builds/run_durations",
			(&bbmetrics.BuilderTarget{}).Type(),
			"Duration between build start and completion",
			&types.MetricMetadata{Units: types.Seconds},
			// Bucketer for 1s..48h range
			distribution.GeometricBucketer(math.Pow(10, 0.053), 100),
			field.String("status"),
			field.String("experiments"),
		),
		BuildDurationScheduling: metric.NewCumulativeDistributionWithTargetType(
			"buildbucket/v2/builds/scheduling_durations",
			(&bbmetrics.BuilderTarget{}).Type(),
			"Duration between build creation and start",
			&types.MetricMetadata{Units: types.Seconds},
			// Bucketer for 1s..48h range
			distribution.GeometricBucketer(math.Pow(10, 0.053), 100),
			field.String("experiments"),
		),
		BuilderPresence: metric.NewBoolWithTargetType(
			"buildbucket/v2/builder/presence",
			(&bbmetrics.BuilderTarget{}).Type(),
			"A constant, always-true metric that indicates the presence of LUCI Builder",
			nil,
		),
		ConsecutiveFailureCount: metric.NewIntWithTargetType(
			"buildbucket/v2/builds/consecutive_failure_count",
			(&bbmetrics.BuilderTarget{}).Type(),
			"Number of consecutive non-successful build terminations since the last successful build.",
			nil,
			field.String("status"),
		),
		MaxAgeScheduled: metric.NewFloatWithTargetType(
			"buildbucket/v2/builds/max_age_scheduled",
			(&bbmetrics.BuilderTarget{}).Type(),
			"Age of the oldest SCHEDULED build",
			&types.MetricMetadata{Units: types.Seconds},
		),
	}

	cmKey = "custom_metrics"
)

// withCustomMetrics returns a new context with the given map of custom metrics.
func withCustomMetrics(ctx context.Context, cms *CustomMetrics) context.Context {
	cms.m.Lock()
	defer cms.m.Unlock()
	return context.WithValue(ctx, &cmKey, cms)
}

// getCustomMetrics returns the CustomMetrics intalled in the current
// context.
// Returns nil if not found in the context.
func getCustomMetrics(ctx context.Context) *CustomMetrics {
	cms := ctx.Value(&cmKey)
	if cms != nil {
		return cms.(*CustomMetrics)
	}
	return nil
}

// getCustomMetricsMap returns the map of custom metrics intalled in the current
// context.
// Returns nil if not found in the context.
func getCustomMetricsMap(ctx context.Context) map[pb.CustomBuildMetricBase]map[string]*CustomMetric {
	cms := getCustomMetrics(ctx)
	if cms != nil {
		return cms.Metrics
	}
	return nil
}

// CustomMetric holds the information about a registered custom metrics.
type CustomMetric struct {
	Metric   types.Metric
	Disabled bool
	// Metric fields.
	// Keep it here so that we could report the correct fields with correct order.
	Fields []string
}

type CustomMetrics struct {
	Metrics map[pb.CustomBuildMetricBase]map[string]*CustomMetric
	m       *sync.Mutex
}

func newMetric(cm *pb.CustomMetric) (types.Metric, error) {
	fields := make([]field.Field, len(cm.Fields))
	for i, f := range cm.Fields {
		fields[i] = field.String(f)
	}

	switch base := cm.GetMetricBase(); base {
	case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CREATED,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_STARTED,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_COMPLETED:
		return metric.NewCounterWithTargetType(
			cm.Name, (&bbmetrics.BuilderTarget{}).Type(), "", nil, fields...), nil

	case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CYCLE_DURATIONS,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_RUN_DURATIONS,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_SCHEDULING_DURATIONS:
		return metric.NewCumulativeDistributionWithTargetType(
			cm.Name, (&bbmetrics.BuilderTarget{}).Type(), "",
			&types.MetricMetadata{Units: types.Seconds},
			// Bucketer for 1s..48h range
			distribution.GeometricBucketer(math.Pow(10, 0.053), 100),
			fields...), nil

	case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_MAX_AGE_SCHEDULED:
		return metric.NewFloatWithTargetType(
			cm.Name, (&bbmetrics.BuilderTarget{}).Type(), "",
			&types.MetricMetadata{Units: types.Seconds}, fields...), nil

	case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_COUNT,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CONSECUTIVE_FAILURE_COUNT:
		return metric.NewIntWithTargetType(
			cm.Name, (&bbmetrics.BuilderTarget{}).Type(), "", nil, fields...), nil

	default:
		return nil, errors.Reason("invalid metric base %s", base).Err()
	}
}

// UpdateCustomMetrics updates the custom metrics to
// * register custom metrics from service config when server starts;
// * add custom metrics that are newly added to service config;
// * disable/enable existing ones according to service config change.
//
// This function should only be called in below cases:
// * when server starts up;
// * when service config is updated.
//
// Each metric with the same name and target can only be created once to
// tsmon metric registry, and removal or update to registered metrics are
// not supported. So
//   - Custom metrics that are removed from service config will not be removed
//     during service config update, instead they will disappear with the next
//     server start. But they will be marked as Disabled.
//   - Custom metrics that have their fields changed will not be updated during
//     service config update. They'll be recreated with the updated fields in
//     the next server start.
func UpdateCustomMetrics(ctx context.Context, globalCfg *pb.SettingsCfg) (context.Context, bool, error) {
	cmInCtx := getCustomMetrics(ctx)
	var v2Custom map[pb.CustomBuildMetricBase]map[string]*CustomMetric
	if cmInCtx != nil {
		v2Custom = cmInCtx.Metrics
	} else {
		v2Custom = make(map[pb.CustomBuildMetricBase]map[string]*CustomMetric)
		cmInCtx = &CustomMetrics{
			Metrics: v2Custom,
			m:       new(sync.Mutex),
		}
	}

	if len(globalCfg.GetCustomMetrics()) == 0 && len(v2Custom) == 0 {
		return ctx, false, nil
	}

	seen := stringset.New(len(globalCfg.CustomMetrics))
	updated := false
	for _, cm := range globalCfg.CustomMetrics {
		seen.Add(cm.Name)
		var ms map[string]*CustomMetric
		var ok bool
		ms, ok = v2Custom[cm.GetMetricBase()]
		if !ok {
			ms = make(map[string]*CustomMetric)
			v2Custom[cm.GetMetricBase()] = ms
		}
		if m, ok := ms[cm.Name]; ok {
			// Only update the Disabled field.
			// all the other changes will take effect in the next server start.
			if m.Disabled != cm.Disabled {
				m.Disabled = cm.Disabled
				updated = true
			}
			continue
		}
		nm, err := newMetric(cm)
		if err != nil {
			return ctx, false, err
		}
		ms[cm.Name] = &CustomMetric{Metric: nm, Disabled: cm.Disabled, Fields: cm.Fields}
		updated = true
	}

	// Disable removed metrics.
	for _, cms := range v2Custom {
		for name, cm := range cms {
			if seen.Has(name) {
				continue
			}
			cm.Disabled = true
			updated = true
		}
	}

	if updated {
		return withCustomMetrics(ctx, cmInCtx), true, nil
	}
	return ctx, false, nil
}
