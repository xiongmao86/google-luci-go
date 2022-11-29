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

package metrics

import "fmt"

var OneDayNominalBasis = CalculationBasis{Residual: false, IntervalDays: 1}
var OneDayResidualBasis = CalculationBasis{Residual: true, IntervalDays: 1}
var ThreeDayNominalBasis = CalculationBasis{Residual: false, IntervalDays: 3}
var ThreeDayResidualBasis = CalculationBasis{Residual: true, IntervalDays: 3}
var SevenDayNominalBasis = CalculationBasis{Residual: false, IntervalDays: 7}
var SevenDayResidualBasis = CalculationBasis{Residual: true, IntervalDays: 7}

var CalculationBases = []CalculationBasis{
	OneDayNominalBasis, OneDayResidualBasis,
	ThreeDayNominalBasis, ThreeDayResidualBasis,
	SevenDayNominalBasis, SevenDayResidualBasis,
}

// CalculationBasis defines a way of calculating a metric.
type CalculationBasis struct {
	// residual is whether failures that are included in bug clusters should
	// be counted in suggested clusters as well.
	Residual bool
	// intervalDays is the number of days of data to include in the metric.
	IntervalDays int
}

func (c CalculationBasis) ColumnSuffix() string {
	suffix := fmt.Sprintf("%vd", c.IntervalDays)
	if c.Residual {
		suffix += "_residual"
	}
	return suffix
}

func (tc *TimewiseCounts) PutValue(value int64, basis CalculationBasis) {
	var counts *Counts
	switch basis.IntervalDays {
	case 1:
		counts = &tc.OneDay
	case 3:
		counts = &tc.ThreeDay
	case 7:
		counts = &tc.SevenDay
	default:
		panic(fmt.Sprintf("invalid calculation basis, interval days = %v", basis.IntervalDays))
	}
	if basis.Residual {
		counts.Residual = value
	} else {
		counts.Nominal = value
	}
}

type TimewiseCounts struct {
	OneDay   Counts
	ThreeDay Counts
	SevenDay Counts
}

// Counts captures the values of an integer-valued metric in different
// calculation bases.
type Counts struct {
	// The statistic value after impact has been reduced by exoneration.
	Nominal int64 `json:"nominal"`
	// The statistic value:
	// - excluding impact already counted under other higher-priority clusters
	//   (I.E. bug clusters.)
	// - after impact has been reduced by exoneration.
	Residual int64 `json:"residual"`
}
