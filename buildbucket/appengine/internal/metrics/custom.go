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

package metrics

import (
	"context"
	"math"
	"sync"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/tsmon"
	"go.chromium.org/luci/common/tsmon/distribution"
	"go.chromium.org/luci/common/tsmon/field"
	"go.chromium.org/luci/common/tsmon/metric"
	"go.chromium.org/luci/common/tsmon/registry"
	"go.chromium.org/luci/common/tsmon/store"
	"go.chromium.org/luci/common/tsmon/types"

	bbmetrics "go.chromium.org/luci/buildbucket/metrics"
	pb "go.chromium.org/luci/buildbucket/proto"
)

var cmKey = "custom_metrics"

// withCustomMetrics returns a new context with the given map of custom metrics.
func withCustomMetrics(ctx context.Context, cms *CustomMetrics) context.Context {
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
	state   *tsmon.State
	m       sync.RWMutex
}

func newMetric(cm *pb.CustomMetric, registry *registry.Registry) (types.Metric, error) {
	fields := make([]field.Field, len(cm.Fields))
	for i, f := range cm.Fields {
		fields[i] = field.String(f)
	}
	opt := &metric.Options{
		TargetType: (&bbmetrics.BuilderTarget{}).Type(),
		Registry:   registry,
	}

	switch base := cm.GetMetricBase(); base {
	case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CREATED,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_STARTED,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_COMPLETED:
		return metric.NewCounterWithOptions(
			cm.Name, opt, "", nil, fields...), nil

	case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CYCLE_DURATIONS,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_RUN_DURATIONS,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_SCHEDULING_DURATIONS:
		return metric.NewCumulativeDistributionWithOptions(
			cm.Name, opt, "",
			&types.MetricMetadata{Units: types.Seconds},
			// Bucketer for 1s..48h range
			distribution.GeometricBucketer(math.Pow(10, 0.053), 100),
			fields...), nil

	case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_MAX_AGE_SCHEDULED:
		return metric.NewFloatWithOptions(
			cm.Name, opt, "",
			&types.MetricMetadata{Units: types.Seconds}, fields...), nil

	case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_COUNT,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CONSECUTIVE_FAILURE_COUNT:
		return metric.NewIntWithOptions(
			cm.Name, opt, "", nil, fields...), nil

	default:
		return nil, errors.Reason("invalid metric base %s", base).Err()
	}
}

func newCustomMetrics(globalCfg *pb.SettingsCfg, registry *registry.Registry) (map[pb.CustomBuildMetricBase]map[string]*CustomMetric, error) {
	v2Custom := make(map[pb.CustomBuildMetricBase]map[string]*CustomMetric)
	for _, cm := range globalCfg.CustomMetrics {
		var ms map[string]*CustomMetric
		var ok bool
		ms, ok = v2Custom[cm.GetMetricBase()]
		if !ok {
			ms = make(map[string]*CustomMetric)
			v2Custom[cm.GetMetricBase()] = ms
		}
		nm, err := newMetric(cm, registry)
		if err != nil {
			return nil, err
		}
		ms[cm.Name] = &CustomMetric{Metric: nm, Disabled: cm.Disabled, Fields: cm.Fields}
	}
	return v2Custom, nil
}

// CreateCustomMetrics creates a CustomMetrics with dedicated tsmon.State to
// register custom metrics from service config, and store it in context.
func CreateCustomMetrics(ctx context.Context, globalCfg *pb.SettingsCfg) (context.Context, bool, error) {
	if len(globalCfg.GetCustomMetrics()) == 0 {
		return ctx, false, nil
	}
	// Create tsmon.State.
	state := tsmon.NewState()
	registry := registry.NewRegistry()
	state.SetRegistry(registry)
	state.SetStore(store.NewInMemory(&bbmetrics.BuilderTarget{}))
	ctx = tsmon.WithState(ctx, state)

	v2Custom, err := newCustomMetrics(globalCfg, registry)
	if err != nil {
		return ctx, false, err
	}

	return withCustomMetrics(ctx, &CustomMetrics{
		Metrics: v2Custom,
		state:   state,
		m:       sync.RWMutex{},
	}), true, nil
}

// stringsEqual compares two string slices by elements and orders.
func stringsEqual(strings1, strings2 []string) bool {
	if len(strings1) != len(strings2) {
		return false
	}
	for i, s := range strings1 {
		if strings2[i] != s {
			return false
		}
	}
	return true
}

// UpdateCustomMetrics can
//   - create a CustomMetrics with dedicated tsmon.State to register custom
//     metrics from service config, and store it in context;
//   - in-place update the existing CustomMetrics in context to
//   - add custom metrics that are newly added to service config;
//   - disable/enable existing ones according to service config change;
//   - recreate a CustomMetrics and replace the old one in context (after
//     flushing all stored data in the old one) to
//   - remove custom metrics from service config;
//   - update custom metrics with changed fields.
//
// This function should only be called when service config is updated.
func UpdateCustomMetrics(ctx context.Context, globalCfg *pb.SettingsCfg) (context.Context, bool, error) {
	cmInCtx := getCustomMetrics(ctx)
	if cmInCtx == nil {
		return CreateCustomMetrics(ctx, globalCfg)
	}

	v2Custom := cmInCtx.Metrics
	if len(globalCfg.GetCustomMetrics()) == 0 && len(v2Custom) == 0 {
		return ctx, false, nil
	}

	cmInCtx.m.Lock()
	defer cmInCtx.m.Unlock()

	seen := stringset.New(len(globalCfg.CustomMetrics))
	updated := false
	needReRegister := false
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
			// Disable/enable a metric can be done in-place.
			if m.Disabled != cm.Disabled {
				m.Disabled = cm.Disabled
				updated = true
			}

			// Updating metric fields requires re-register CustomMetrics.
			if !stringsEqual(m.Fields, cm.Fields) {
				needReRegister = true
				break
			}
			continue
		}

		// Adding a metric can be done in-place.
		nm, err := newMetric(cm, cmInCtx.state.Registry())
		if err != nil {
			return ctx, false, err
		}
		ms[cm.Name] = &CustomMetric{Metric: nm, Disabled: cm.Disabled, Fields: cm.Fields}
		updated = true
	}

	// Check removed metrics.
	for _, cms := range v2Custom {
		for name, _ := range cms {
			if !seen.Has(name) {
				needReRegister = true
				break
			}
		}
	}

	if needReRegister {
		// Flush existing metrics first.
		if err := cmInCtx.state.Flush(ctx, nil); err != nil {
			return ctx, false, err
		}

		newReg := registry.NewRegistry()
		newV2Custom, err := newCustomMetrics(globalCfg, newReg)
		if err != nil {
			return ctx, false, err
		}
		cmInCtx.state.SetRegistry(newReg)
		cmInCtx.Metrics = newV2Custom
	}

	if updated || needReRegister {
		return withCustomMetrics(ctx, cmInCtx), true, nil
	}
	return ctx, false, nil
}
