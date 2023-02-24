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

package evaluation

import (
	"math"
	"sort"
)

type Distribution struct {
	Values []float64
}

func (s Distribution) Add(value float64) Distribution {
	s.Values = append(s.Values, value)
	return s
}

func (s Distribution) Combine(other Distribution) Distribution {
	return Distribution{
		Values: append(s.Values, other.Values...),
	}
}

func (s Distribution) Min() float64 {
	if len(s.Values) == 0 {
		return math.NaN()
	}
	s.sortInPlace()
	return s.Values[0]
}

func (s Distribution) Max() float64 {
	if len(s.Values) == 0 {
		return math.NaN()
	}
	s.sortInPlace()
	return s.Values[len(s.Values)-1]
}

func (s Distribution) Percentile(percentile float64) float64 {
	if len(s.Values) == 0 {
		return math.NaN()
	}
	s.sortInPlace()
	index := int(float64(len(s.Values)-1) * percentile / 100.0)
	return s.Values[index]
}

func (s Distribution) sortInPlace() {
	sort.Slice(s.Values, func(i, j int) bool {
		return s.Values[i] < s.Values[j]
	})
}
