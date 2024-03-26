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
	"reflect"
	"strings"

	"go.chromium.org/luci/buildbucket/appengine/internal/config"
	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/data/strpair"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/tsmon/distribution"
	"go.chromium.org/luci/common/tsmon/field"
	"go.chromium.org/luci/common/tsmon/metric"
	"go.chromium.org/luci/common/tsmon/types"
	"google.golang.org/protobuf/reflect/protoreflect"
)

var (
	cmBaseCreated                 map[string]metric.Counter
	cmBaseStarted                 map[string]metric.Counter
	cmBaseCompleted               map[string]metric.Counter
	cmBaseCycleDuration           map[string]metric.CumulativeDistribution
	cmBaseRunDuration             map[string]metric.CumulativeDistribution
	cmBaseSchedulingDuration      map[string]metric.CumulativeDistribution
	cmBaseMaxAgeScheduled         map[string]metric.Float
	cmBaseCount                   map[string]metric.Int
	cmBaseConsecutiveFailureCount map[string]metric.Int
	cmFields                      map[string][]field.Field
)

func init() {
	cmBaseCreated = make(map[string]metric.Counter)
	cmBaseStarted = make(map[string]metric.Counter)
	cmBaseCompleted = make(map[string]metric.Counter)
	cmBaseCycleDuration = make(map[string]metric.CumulativeDistribution)
	cmBaseRunDuration = make(map[string]metric.CumulativeDistribution)
	cmBaseSchedulingDuration = make(map[string]metric.CumulativeDistribution)
	cmBaseMaxAgeScheduled = make(map[string]metric.Float)
	cmBaseCount = make(map[string]metric.Int)
	cmBaseConsecutiveFailureCount = make(map[string]metric.Int)
	cmFields = make(map[string][]field.Field)
}

// DeclareCustomMetrics creates custom metric instance.
func DeclareCustomMetrics(ctx context.Context) {
	globalCfg, err := config.GetSettingsCfg(ctx)
	if err != nil {
		logging.Errorf(ctx, "error getting global config: %q", err)
		return
	}
	if globalCfg.CustomBuildMetricsConfig != nil {
		for _, cm := range globalCfg.CustomBuildMetricsConfig.CustomMetrics {
			ff := []field.Field{}
			for _, f := range cm.Fields {
				ff = append(ff, field.String(f))
			}
			if _, ok := cmFields[cm.Name]; ok {
				logging.Errorf(ctx, "error declaring metric: %q already defined", cm.Name)
				continue
			}
			cmFields[cm.Name] = ff
			switch cm.GetMetricBase() {
			case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CREATED:
				cmBaseCreated[cm.Name] = metric.NewCounter(
					cm.Name,
					cm.Description,
					nil,
					ff...,
				)
			case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_STARTED:
				cmBaseStarted[cm.Name] = metric.NewCounter(
					cm.Name,
					cm.Description,
					nil,
					ff...,
				)
			case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_COMPLETED:
				cmBaseCompleted[cm.Name] = metric.NewCounter(
					cm.Name,
					cm.Description,
					nil,
					ff...,
				)
			case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CYCLE_DURATIONS:
				cmBaseCycleDuration[cm.Name] = metric.NewCumulativeDistribution(
					cm.Name,
					cm.Description,
					&types.MetricMetadata{Units: types.Seconds},
					// Bucketer for 1s..48h range
					//
					// python3 -c "print(((10**0.053)**100) / (60*60))"
					// 55.42395319358006
					distribution.GeometricBucketer(math.Pow(10, 0.053), 100),
					ff...,
				)
			case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_RUN_DURATIONS:
				cmBaseRunDuration[cm.Name] = metric.NewCumulativeDistribution(
					cm.Name,
					cm.Description,
					&types.MetricMetadata{Units: types.Seconds},
					// Bucketer for 1s..48h range
					//
					// python3 -c "print(((10**0.053)**100) / (60*60))"
					// 55.42395319358006
					distribution.GeometricBucketer(math.Pow(10, 0.053), 100),
					ff...,
				)
			case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_SCHEDULING_DURATIONS:
				cmBaseSchedulingDuration[cm.Name] = metric.NewCumulativeDistribution(
					cm.Name,
					cm.Description,
					&types.MetricMetadata{Units: types.Seconds},
					// Bucketer for 1s..48h range
					//
					// python3 -c "print(((10**0.053)**100) / (60*60))"
					// 55.42395319358006
					distribution.GeometricBucketer(math.Pow(10, 0.053), 100),
					ff...,
				)
			case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_COUNT:
				cmBaseCount[cm.Name] = metric.NewInt(
					cm.Name,
					cm.Description,
					nil,
					ff...,
				)
			case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_CONSECUTIVE_FAILURE_COUNT:
				cmBaseConsecutiveFailureCount[cm.Name] = metric.NewInt(
					cm.Name,
					cm.Description,
					nil,
					ff...,
				)
			case pb.CustomBuildMetricBase_CUSTOM_BUILD_METRIC_BASE_MAX_AGE_SCHEDULED:
				cmBaseMaxAgeScheduled[cm.Name] = metric.NewFloat(
					cm.Name,
					cm.Description,
					&types.MetricMetadata{Units: types.Seconds},
					ff...,
				)
			}
		}
	}
}

// InsertCustomMetrics updates custom metrics for a build base created event.
func InsertCustomMetricsBaseCreated(ctx context.Context, b *model.Build) {
	for name, m := range cmBaseCreated {
		if passPredicates(b, name) {
			fv := getFieldValues(b, name)
			m.Add(ctx, 1, fv...)
		}
	}
}

func InsertCustomMetricsBaseStarted(ctx context.Context, b *model.Build) {
	for name, m := range cmBaseStarted {
		if passPredicates(b, name) {
			fv := getFieldValues(b, name)
			m.Add(ctx, 1, fv...)
		}
	}
}

func InsertCustomMetricsBaseCompleted(ctx context.Context, b *model.Build) {
	for name, m := range cmBaseCompleted {
		if passPredicates(b, name) {
			fv := getFieldValues(b, name)
			m.Add(ctx, 1, fv...)
		}
	}
}

func InsertCustomMetricsSchedulingDuration(ctx context.Context, b *model.Build, t float64) {
	for name, m := range cmBaseSchedulingDuration {
		if passPredicates(b, name) {
			fv := getFieldValues(b, name)
			m.Add(ctx, t, fv...)
		}
	}
}

func InsertCustomMetricsCycleDuration(ctx context.Context, b *model.Build, t float64) {
	for name, m := range cmBaseCycleDuration {
		if passPredicates(b, name) {
			fv := getFieldValues(b, name)
			m.Add(ctx, t, fv...)
		}
	}
}

func InsertCustomMetricsRunDuration(ctx context.Context, b *model.Build, t float64) {
	for name, m := range cmBaseRunDuration {
		if passPredicates(b, name) {
			fv := getFieldValues(b, name)
			m.Add(ctx, t, fv...)
		}
	}
}

func InsertCustomMetricsMaxAgeScheduled(ctx context.Context, b *model.Build, t float64) {
	for name, m := range cmBaseMaxAgeScheduled {
		if passPredicates(b, name) {
			fv := getFieldValues(b, name)
			m.Set(ctx, t, fv...)
		}
	}
}

func passPredicates(b *model.Build, name string) bool {
	return true
}

func tagMap(b *model.Build) map[string]string {
	m := make(map[string]string)
	for _, tag := range b.Tags {
		k, v := strpair.Parse(tag)
		m[k] = v
	}
	return m
}
func getFieldValues(b *model.Build, name string) []any {
	fv := []any{}
	tm := tagMap(b)
	//"   pbreflect := pb.ProtoReflect()
	//  fd := pbreflect.Descriptor().Fields().ByJSONName("Variable2")
	// if !fd.IsList() {
	//    t.Fatal("expected a list")
	// }
	// l := pbreflect.Get(fd).List()"

	// branch channel, os, final_step.
	for _, f := range cmFields[name] {
		// need to use field name to find field value in build
		v := ""
		switch f.Name {
		case "status":
			v = pb.Status_name[int32(b.Status)]
		case "experiments":
			v = b.ExperimentsString()
		case "inputSomething":
			v = "someinputparser"
		case "branch":
			v = tm["branch"]
		default:
			v = fmt.Sprintf("%s_UNDEFINED", f.Name)
		}
		fv = append(fv, v)
	}
	return fv
}

func findValueByFullName(v interface{}, fullName string) (interface{}, error) {
	val := reflect.ValueOf(v)
	kind := val.Kind()

	if kind != reflect.Struct {
		return nil, fmt.Errorf("not a struct")
	}

	path := strings.Split(fullName, ".")

	for _, name := range path {
		field := val.FieldByName(name)
		if !field.IsValid() {
			return nil, fmt.Errorf("field not found: %s", name)
		}

		// If it's a nested struct, recurse
		if field.Kind() == reflect.Struct {
			result, err := findValueByFullName(field.Interface(), strings.Join(path[1:], "."))
			if err != nil {
				return nil, err
			}
			return result, nil
		}

		val = field
	}

	return val.Interface(), nil
}

func FindFieldValueByFullName(msg *pb.Build, fullName string) (interface{}, error) {

	// Split the full name into components
	path := strings.Split(fullName, ".")

	current := msg.ProtoReflect()
	for i, name := range path {
		fd := current.Descriptor().Fields().ByName(protoreflect.Name(name))
		if fd == nil {
			return nil, fmt.Errorf("field not found: %s in message %s", name, current.Descriptor().FullName())
		}

		// Handle nested messages
		if fd.Kind() == protoreflect.MessageKind {
			if current.Get(fd).IsValid() {
				current = current.Get(fd).Message()
			} else {
				// Field is not set
				return nil, nil
			}
		} else {
			// Last element in the path, return the value
			if i == len(path)-1 {
				return current.Get(fd).Interface(), nil
			} else {
				return nil, fmt.Errorf("expected a nested message at field %s", name)
			}
		}
	}

	return nil, fmt.Errorf("field path not found: %s", fullName)
}
