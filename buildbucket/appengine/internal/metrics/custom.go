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
	"fmt"
	"math"
	"sync"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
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

// CustomMetric is an interface to report custom metrics.
type CustomMetric interface {
	getDisabled() bool
	setDisable(disabled bool)
	getFields() []string
	report(ctx context.Context, value any, fields []any)
}

// customeMetricInfo holds the information about a registered custom metrics.
type customeMetricInfo struct {
	disabled bool
	// Metric fields.
	// Keep it here so that we could report the correct fields with correct order.
	fields []string
}

func (cmi *customeMetricInfo) getDisabled() bool {
	return cmi.disabled
}

func (cmi *customeMetricInfo) setDisable(disabled bool) {
	cmi.disabled = disabled
}

func (cmi *customeMetricInfo) getFields() []string {
	return cmi.fields
}

type counter struct {
	metric.Counter
	*customeMetricInfo
}

func (c *counter) report(ctx context.Context, value any, fields []any) {
	v, ok := value.(int64)
	if !ok {
		panic(fmt.Sprintf("cannot convert %q to int64", value))
	}
	c.Add(ctx, v, fields...)
	return
}

type cumulativeDistribution struct {
	metric.CumulativeDistribution
	*customeMetricInfo
}

func (cd *cumulativeDistribution) report(ctx context.Context, value any, fields []any) {
	v, ok := value.(float64)
	if !ok {
		panic(fmt.Sprintf("cannot convert %q to float64", value))
	}
	cd.Add(ctx, v, fields...)
	return
}

type float struct {
	metric.Float
	*customeMetricInfo
}

func (f *float) report(ctx context.Context, value any, fields []any) {
	v, ok := value.(float64)
	if !ok {
		panic(fmt.Sprintf("cannot convert %q to float64", value))
	}
	f.Set(ctx, v, fields...)
	return
}

type int struct {
	metric.Int
	*customeMetricInfo
}

func (i *int) report(ctx context.Context, value any, fields []any) {
	v, ok := value.(int64)
	if !ok {
		panic(fmt.Sprintf("cannot convert %q to int64", value))
	}
	i.Set(ctx, v, fields...)
	return
}

// withCustomMetrics returns a new context with the given map of custom metrics.
func withCustomMetrics(ctx context.Context, cms *CustomMetrics) context.Context {
	return context.WithValue(ctx, &cmKey, cms)
}

// getCustomMetrics returns the CustomMetrics intalled in the current context.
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
func getCustomMetricsMap(ctx context.Context) map[pb.CustomBuildMetricBase]map[string]CustomMetric {
	cms := getCustomMetrics(ctx)
	if cms != nil {
		return cms.metrics
	}
	return nil
}

// CustomMetrics holds the custom metrics and a dedicated tsmon state to report
// metrics to.
type CustomMetrics struct {
	metrics map[pb.CustomBuildMetricBase]map[string]CustomMetric
	state   *tsmon.State
	buf     []*Report
	m       sync.RWMutex
}

type Report struct {
	Base     pb.CustomBuildMetricBase
	Name     string
	FieldMap map[string]string
	Value    any
}

// CreateCustomMetrics reates a CustomMetrics with dedicated tsmon.State to
// register custom metrics from service config, and store it in context.
//
// This function should only be called at server start up.
func CreateCustomMetrics(ctx context.Context, globalCfg *pb.SettingsCfg) (context.Context, error) {
	cmsInCtx, err := createCustomMetrics(globalCfg)
	if err != nil {
		return ctx, err
	}
	if len(cmsInCtx.metrics) == 0 {
		return ctx, nil
	}
	return withCustomMetrics(ctx, cmsInCtx), nil
}

// createCustomMetrics creates a CustomMetrics with dedicated tsmon.State to
// register custom metrics from service config, and store it in context.
func createCustomMetrics(globalCfg *pb.SettingsCfg) (*CustomMetrics, error) {
	state := newState()
	v2Custom, err := createCustomMetricMap(globalCfg, state.Registry())
	if err != nil {
		return nil, err
	}

	return &CustomMetrics{
		metrics: v2Custom,
		state:   state,
		m:       sync.RWMutex{},
	}, nil
}

func newState() *tsmon.State {
	state := tsmon.NewState()
	registry := registry.NewRegistry()
	state.SetRegistry(registry)
	state.SetStore(store.NewInMemory(&bbmetrics.BuilderTarget{}))
	return state
}

func createCustomMetricMap(globalCfg *pb.SettingsCfg, registry *registry.Registry) (map[pb.CustomBuildMetricBase]map[string]CustomMetric, error) {
	v2Custom := make(map[pb.CustomBuildMetricBase]map[string]CustomMetric)
	for _, cm := range globalCfg.CustomMetrics {
		var ms map[string]CustomMetric
		var ok bool
		ms, ok = v2Custom[cm.GetMetricBase()]
		if !ok {
			ms = make(map[string]CustomMetric)
			v2Custom[cm.GetMetricBase()] = ms
		}
		nm, err := newMetric(cm, registry)
		if err != nil {
			return nil, err
		}
		ms[cm.Name] = nm
	}
	return v2Custom, nil
}

func newMetric(cm *pb.CustomMetric, registry *registry.Registry) (CustomMetric, error) {
	fields := make([]field.Field, len(cm.Fields))
	for i, f := range cm.Fields {
		fields[i] = field.String(f)
	}
	opt := &metric.Options{
		TargetType: (&bbmetrics.BuilderTarget{}).Type(),
		Registry:   registry,
	}

	info := &customeMetricInfo{
		disabled: cm.Disabled,
		fields:   cm.Fields,
	}

	switch base := cm.GetMetricBase(); base {
	case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CREATED,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_STARTED,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_COMPLETED:
		return &counter{
			metric.NewCounterWithOptions(cm.Name, opt, "", nil, fields...),
			info,
		}, nil

	case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CYCLE_DURATIONS,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_RUN_DURATIONS,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_SCHEDULING_DURATIONS:
		return &cumulativeDistribution{
			metric.NewCumulativeDistributionWithOptions(
				cm.Name, opt, "",
				&types.MetricMetadata{Units: types.Seconds},
				// Bucketer for 1s..48h range
				distribution.GeometricBucketer(math.Pow(10, 0.053), 100),
				fields...), info}, nil

	case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_MAX_AGE_SCHEDULED:
		return &float{
			metric.NewFloatWithOptions(
				cm.Name, opt, "",
				&types.MetricMetadata{Units: types.Seconds}, fields...), info}, nil

	case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_COUNT,
		pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CONSECUTIVE_FAILURE_COUNT:
		return &int{
			metric.NewIntWithOptions(cm.Name, opt, "", nil, fields...), info}, nil

	default:
		return nil, errors.Reason("invalid metric base %s", base).Err()
	}
}

// updateCustomMetrics
// - in-place updates the existing custom metric map to
//   - add custom metrics that are newly added to service config;
//   - disable/enable existing ones according to service config change;
//
// - or recreates a CustomMetrics and state to
//   - remove custom metrics from service config;
//   - update custom metrics with changed fields.
func updateCustomMetrics(ctx context.Context, v2Custom map[pb.CustomBuildMetricBase]map[string]CustomMetric, state *tsmon.State, globalCfg *pb.SettingsCfg) (map[pb.CustomBuildMetricBase]map[string]CustomMetric, *tsmon.State, error) {
	if len(globalCfg.GetCustomMetrics()) == 0 && len(v2Custom) == 0 {
		return v2Custom, state, nil
	}

	seen := stringset.New(len(globalCfg.CustomMetrics))
	updated := false
	needNewState := false
	for _, cm := range globalCfg.CustomMetrics {
		seen.Add(cm.Name)
		var ms map[string]CustomMetric
		var ok bool
		ms, ok = v2Custom[cm.GetMetricBase()]
		if !ok {
			ms = make(map[string]CustomMetric)
			v2Custom[cm.GetMetricBase()] = ms
		}
		if m, ok := ms[cm.Name]; ok {
			// Disable/enable a metric can be done in-place.
			if m.getDisabled() != cm.Disabled {
				m.setDisable(cm.Disabled)
				updated = true
			}

			// Updating metric fields requires re-register CustomMetrics.
			if !stringsEqual(m.getFields(), cm.Fields) {
				needNewState = true
				break
			}
			continue
		}

		// Adding a metric can be done in-place.
		nm, err := newMetric(cm, state.Registry())
		if err != nil {
			return v2Custom, state, err
		}
		ms[cm.Name] = nm
		updated = true
	}

	// Check removed metrics.
	for _, cms := range v2Custom {
		for name := range cms {
			if !seen.Has(name) {
				needNewState = true
				break
			}
		}
	}

	if needNewState {
		newCms, err := createCustomMetrics(globalCfg)
		if err != nil {
			// Creating new state fails, return the old one.
			return v2Custom, state, err
		}
		logging.Infof(ctx, "re-created custom metrics")
		return newCms.metrics, newCms.state, nil
	}

	if updated {
		logging.Infof(ctx, "updated custom metrics")
	}

	return v2Custom, state, nil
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
