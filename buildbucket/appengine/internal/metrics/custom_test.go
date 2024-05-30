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
	"testing"

	"google.golang.org/protobuf/encoding/prototext"

	"go.chromium.org/luci/common/tsmon"
	"go.chromium.org/luci/common/tsmon/metric"

	pb "go.chromium.org/luci/buildbucket/proto"

	. "github.com/smartystreets/goconvey/convey"
)

var testContext context.Context

var cfgContent = `
	custom_metrics {
		name: "/chrome/infra/custom/builds/created",
		fields: "os",
		metric_base: CUSTOM_BUILD_METRIC_BASE_CREATED,
	}
	custom_metrics {
		name: "/chrome/infra/custom/builds/started",
		fields: "os",
		metric_base: CUSTOM_BUILD_METRIC_BASE_STARTED,
	}
	custom_metrics {
		name: "/chrome/infra/custom/builds/completed",
		fields: "os",
		metric_base: CUSTOM_BUILD_METRIC_BASE_COMPLETED,
	}
	custom_metrics {
		name: "/chrome/infra/custom/builds/run_duration",
		fields: "os",
		metric_base: CUSTOM_BUILD_METRIC_BASE_RUN_DURATIONS,
	}
	custom_metrics {
		name: "/chrome/infra/custom/builds/max_age",
		fields: "os",
		metric_base: CUSTOM_BUILD_METRIC_BASE_MAX_AGE_SCHEDULED,
	}
	custom_metrics {
		name: "/chrome/infra/custom/builds/count",
		fields: "os",
		metric_base: CUSTOM_BUILD_METRIC_BASE_COUNT,
	}
`

func init() {
	testContext = resetCustomMetrics(context.Background())
}

func resetCustomMetrics(ctx context.Context) context.Context {
	cfg := &pb.SettingsCfg{}
	prototext.Unmarshal([]byte(cfgContent), cfg)
	ctx, _, _ = UpdateCustomMetrics(ctx, cfg)
	return ctx
}

func TestUpdateCustomMetrics(t *testing.T) {
	ctx, _ := tsmon.WithDummyInMemory(testContext)
	Convey("UpdateCustomMetrics", t, func() {

		var err error
		var updated bool

		globalCfg := &pb.SettingsCfg{}
		prototext.Unmarshal([]byte(cfgContent), globalCfg)

		Convey("check metrics from test context", func() {
			v2Custom := getCustomMetricsMap(ctx)
			startM := v2Custom[pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_STARTED]["/chrome/infra/custom/builds/started"].Metric
			_, ok := startM.(metric.Counter)
			So(ok, ShouldBeTrue)
			runDurationM := v2Custom[pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_RUN_DURATIONS]["/chrome/infra/custom/builds/run_duration"].Metric
			_, ok = runDurationM.(metric.CumulativeDistribution)
			So(ok, ShouldBeTrue)
			maxAgeM := v2Custom[pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_MAX_AGE_SCHEDULED]["/chrome/infra/custom/builds/max_age"].Metric
			_, ok = maxAgeM.(metric.Float)
			So(ok, ShouldBeTrue)
			countM := v2Custom[pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_COUNT]["/chrome/infra/custom/builds/count"].Metric
			_, ok = countM.(metric.Int)
			So(ok, ShouldBeTrue)
		})
		Convey("update existing one's fields", func() {
			globalCfg.CustomMetrics[0].Fields = append(globalCfg.CustomMetrics[0].Fields, "new_field")
			ctx, updated, err = UpdateCustomMetrics(ctx, globalCfg)
			So(err, ShouldBeNil)
			So(updated, ShouldBeFalse)
			v2Custom := getCustomMetricsMap(ctx)
			So(v2Custom[pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_STARTED]["/chrome/infra/custom/builds/started"].Fields, ShouldResemble, []string{"os"})
		})
		Convey("disable existing", func() {
			globalCfg.CustomMetrics[0].Disabled = true
			ctx, updated, err = UpdateCustomMetrics(ctx, globalCfg)
			So(err, ShouldBeNil)
			So(updated, ShouldBeTrue)
			v2Custom := getCustomMetricsMap(ctx)
			So(v2Custom[pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CREATED]["/chrome/infra/custom/builds/created"].Disabled, ShouldBeTrue)
		})
		Convey("enable disabled", func() {
			globalCfg.CustomMetrics[0].Disabled = false
			ctx, updated, err = UpdateCustomMetrics(ctx, globalCfg)
			So(err, ShouldBeNil)
			So(updated, ShouldBeTrue)
			v2Custom := getCustomMetricsMap(ctx)
			So(v2Custom[pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CREATED]["/chrome/infra/custom/builds/created"].Disabled, ShouldBeFalse)
		})
		Convey("add new", func() {
			globalCfg.CustomMetrics = append(globalCfg.CustomMetrics, &pb.CustomMetric{
				Name:   "chrome/infra/custom/builds/another_started",
				Fields: []string{"os"},
				Class: &pb.CustomMetric_MetricBase{
					MetricBase: pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_STARTED,
				},
			})
			ctx, updated, err = UpdateCustomMetrics(ctx, globalCfg)
			So(err, ShouldBeNil)
			So(updated, ShouldBeTrue)
			v2Custom := getCustomMetricsMap(ctx)
			So(len(v2Custom[pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_STARTED]), ShouldEqual, 2)
		})
		Convey("disable removed", func() {
			globalCfg.CustomMetrics = nil
			ctx, updated, err = UpdateCustomMetrics(ctx, globalCfg)
			So(err, ShouldBeNil)
			So(updated, ShouldBeTrue)
			v2Custom := getCustomMetricsMap(ctx)
			for _, cms := range v2Custom {
				for _, cm := range cms {
					So(cm.Disabled, ShouldBeTrue)
				}
			}
		})
	})
}
