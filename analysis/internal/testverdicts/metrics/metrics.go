// Copyright 2023 The LUCI Authors.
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

// Package metrics provides a framework for cluster-based metrics.
package metrics

import (
	"fmt"
	"regexp"
	"strings"

	configpb "go.chromium.org/luci/analysis/proto/config"
	"go.chromium.org/luci/common/errors"
)

// MetricIDPattern defines the valid format for metric identifiers.
// Metric identifiers must be valid google.aip.dev/122 resource ID segments.
const MetricIDPattern = `[a-z](?:[a-z0-9-]{0,61}[a-z0-9])?`

// metricIDRE defines a regular expression that matches valid metrc identifiers.
var metricIDRE = regexp.MustCompile(`^` + MetricIDPattern + `$`)

// Standard metrics.
var (
	// The number of verdicts.
	TotalVerdicts = metricBuilder{
		ID:                "total-verdicts",
		HumanReadableName: "Total Verdicts",
		Description:       "The number of verdicts.",
		DefaultConfig: Configuration{
			SortPriority: 100,
			IsDefault:    true,
		},
		// Count every verdict.
	}.Build()

	// The number of flaky verdicts.
	FlakyVerdicts = metricBuilder{
		ID:                "flaky-verdicts",
		HumanReadableName: "Flaky Verdicts",
		Description:       "The number of flaky verdicts.",
		DefaultConfig: Configuration{
			SortPriority: 300,
			IsDefault:    true,
		},
		FilterSQL: `status = "FLAKY"`,
		// Count every verdict.
	}.Build()

	// The number of variants.
	TotalVariants = metricBuilder{
		ID:                "total-variants",
		HumanReadableName: "Total Number of Variants",
		Description:       "The number of variants that contain any verdicts.",
		DefaultConfig: Configuration{
			SortPriority: 200,
			IsDefault:    true,
		},
		CountSQL: `CONCAT(test_id, variant_hash)`,
	}.Build()

	// The number of variants.
	VariantsWithFlakyVerdicts = metricBuilder{
		ID:                "variants-with-flaky-verdicts",
		HumanReadableName: "Number of Variants With Flaky Verdicts",
		Description:       "The number of variants that contain at least one flaky verdict.",
		DefaultConfig: Configuration{
			SortPriority: 400,
			IsDefault:    true,
		},
		FilterSQL: `status = "FLAKY"`,
		CountSQL:  `CONCAT(test_id, variant_hash)`,
	}.Build()
	// ComputedMetrics is the set of metrics computed for each cluster and
	// stored on the cluster summaries table.
	ComputedMetrics = []BaseDefinition{TotalVerdicts, FlakyVerdicts, TotalVariants, VariantsWithFlakyVerdicts}
)

// ByID returns the metric with the given ID, if any.
func ByID(id ID) (BaseDefinition, error) {
	for _, metric := range ComputedMetrics {
		if metric.ID == id {
			return metric, nil
		}
	}
	return BaseDefinition{}, errors.Reason("no metric with ID %q", id.String()).Err()
}

// MustByID returns the metric with the given ID and panic if no metric with the id exists.
func MustByID(id ID) BaseDefinition {
	for _, metric := range ComputedMetrics {
		if metric.ID == id {
			return metric
		}
	}
	panic(fmt.Sprintf("no metric with ID %q", id.String()))
}

// metricBuilder provides a way of building a new metric definition.
type metricBuilder struct {
	// ID is the identifier of the metric. It must be a valid AIP-122
	// Resource ID Segment (matching `^[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`),
	// as it will be prefixed by "metrics/" to become the metric's
	// resource name.
	ID string

	// A human readable name for the metric. Appears on the user interface.
	HumanReadableName string

	// A human readable descripton of the metric. Appears on the user interface
	// behind a help tooltip.
	Description string

	// The default values of metric properties that can be overriden by
	// individual LUCI Projects.
	DefaultConfig Configuration

	// A predicate on failures, that defines which failures are included in
	// the metric. See Definition.FilterSQL for more details.
	FilterSQL string

	// An expression that defines the distinct items to count.
	// See Definition.CountSQL for more details.
	CountSQL string
}

func (m metricBuilder) Build() BaseDefinition {
	if !metricIDRE.MatchString(m.ID) {
		panic(fmt.Sprintf("metric ID %q does not match expected pattern", m.ID))
	}
	// The UI makes assumptions that these fields will be set.
	if m.HumanReadableName == "" {
		panic("human readable name must be set")
	}
	if m.Description == "" {
		panic("description must be set")
	}
	if m.DefaultConfig.SortPriority <= 0 {
		panic("sort priority must be set to a positive integer")
	}
	return BaseDefinition{
		ID:                ID(m.ID),
		HumanReadableName: m.HumanReadableName,
		Description:       m.Description,
		DefaultConfig:     m.DefaultConfig,
		BaseColumnName:    strings.ReplaceAll(m.ID, "-", "_"),
		FilterSQL:         m.FilterSQL,
		CountSQL:          m.CountSQL,
	}
}

// ID is an identifier of a metric. For example, "human-cls-failed-presubmit".
// It should be a valid AIP-122 Resource ID Segment.
type ID string

func (i ID) String() string {
	return string(i)
}

// Configuration represents properties of a metric that can be overriden
// by a LUCI project.
type Configuration struct {
	// SortPriority is a number that defines the order by which metrics are
	// sorted by default.The metric with the highest sort priority
	// will define the primary sort order, followed by the metric with the
	// second highest sort priority, and so on.
	SortPriority int

	// IsDefault indicates whether this metric is shown by default in the UI.
	IsDefault bool
}

// BaseDefinition represents the built-in definition of a metric.
// It does not include the parts of the metric definition which can
// be overriden by individual LUCI Project.
type BaseDefinition struct {
	// ID is the identifier of the metric, for example "human-cls-failed-presubmit".
	// This is the same as the AIP-122 resource name of the metric,
	// excluding "metrics/".
	ID ID

	// A human readable name for the metric. Appears on the user interface.
	HumanReadableName string

	// A human readable descripton of the metric. Appears on the user interface
	// behind a help tooltip.
	Description string

	// BaseColumnName is the name of the metric to use in SQL column names.
	// It is the same as the identifier ID, but with hypens (-) replaced with
	// underscores.
	BaseColumnName string

	// The predicate on failures, that defines when an item is eligible to be
	// counted. Fields on the clustered_failures table may be accessed via the
	// prefix "f.".
	// For example, to count over failures on critical builds, use:
	// "f.build_critical".
	//
	// If no filtering is desired, this is left blank.
	FilterSQL string

	// An expression that defines the distinct items to count. Fields on the
	// clustered_failures table may be accessed via the prefix "f.".
	//
	// For example, to count distinct changelists, use:
	// `IF(ARRAY_LENGTH(f.changelists)>0,
	//	  CONCAT(f.changelists[OFFSET(0)].host, f.changelists[OFFSET(0)].change),
	// NULL)`
	// While this may return NULL for items not to be counted, it is generally
	// preferred to use FilterSQL for that purpose.
	//
	// If failures are to be counted instead of distinct items, this is left blank.
	CountSQL string

	// DefaultConfig represents the default configuration for the metric.
	DefaultConfig Configuration
}

// ColumnName returns a column name to use for the metric in queries, with
// metric_ prefix used to namespace the column name to avoid name collisions
// with other predefined columns, and the specified suffix used to namespace
// the column name within other columns for the same metric.
func (m BaseDefinition) ColumnName(suffix string) string {
	return "metric_" + m.BaseColumnName + "_" + suffix
}

// AdaptToProject completes the definition of a built-in metric, by
// attaching LUCI Project-specific configuration.
func (m BaseDefinition) AdaptToProject(project string, cfg *configpb.Metrics) Definition {
	var overrides *configpb.Metrics_MetricOverride
	for _, o := range cfg.GetOverrides() {
		if o.MetricId == string(m.ID) {
			overrides = o
			break
		}
	}
	config := m.DefaultConfig
	if overrides != nil {
		if overrides.IsDefault != nil {
			config.IsDefault = *overrides.IsDefault
		}
		if overrides.SortPriority != nil {
			config.SortPriority = int(*overrides.SortPriority)
		}
	}
	return Definition{
		Name:           fmt.Sprintf("projects/%s/metrics/%s", project, string(m.ID)),
		BaseDefinition: m,
		Config:         config,
	}
}

// Definition represents the complete definition of a metric for a LUCI Project.
// It includes the values of metric properties that the project can override.
type Definition struct {
	BaseDefinition

	// The AIP-122 resource name of the metric.
	// E.g. "projects/chromium/metrics/human-cls-failed-presubmit"
	Name string

	// Config represents the configuration of the metric for the LUCI Project.
	Config Configuration
}
