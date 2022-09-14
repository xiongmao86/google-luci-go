// Copyright 2022 The LUCI Authors.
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

package changelist

import (
	"math"
	"time"

	"go.chromium.org/luci/common/tsmon/distribution"
	"go.chromium.org/luci/common/tsmon/field"
	"go.chromium.org/luci/common/tsmon/metric"
	"go.chromium.org/luci/common/tsmon/types"
)

var (
	metricCLFetchLatency = metric.NewCumulativeDistribution(
		"cv/internal/changelist/fetch_latency",
		"Distribution of the time elapsed "+
			"from the time of a Gerrit update event occurrence "+
			"to the time of the changelist state snapshotted in CV",
		// Gerrit API truncates microseconds off of Changelist updated time
		// in GetChange().
		&types.MetricMetadata{Units: types.Seconds},
		// Bucketer for 1s...8h range since anything above 8h is too bad.
		distribution.GeometricBucketer(
			math.Pow(float64(8*time.Hour/time.Second), 1.0/100), 100,
		),
		field.String("requester"),
	)
	// metricCLUpdated tracks the occurrences of completed UpdateCLTask(s)
	// that performed backend.Fetch.
	metricCLFetched = metric.NewCounter(
		"cv/internal/changelist/fetched",
		"Occurrences of UpdateCLTask processed with a fetch operation.",
		nil,
		field.String("requester"),
		// Whether the CL Update actually mutated the DS entry.
		// If false, it's either
		// - the CL Update wasn't necessary
		// - Gerrit API returned stale data
		field.Bool("changed"),
	)
)
