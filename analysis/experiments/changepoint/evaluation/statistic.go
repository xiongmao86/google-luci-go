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

type Statistic struct {
	// The sum of cross entropy values for each sample.
	Sum float64
	// The number of samples evaluated.
	Count int
}

func (s Statistic) Add(value float64) Statistic {
	s.Sum += value
	s.Count += 1
	return s
}

func (s Statistic) Combine(other Statistic) Statistic {
	return Statistic{
		Sum:   s.Sum + other.Sum,
		Count: s.Count + other.Count,
	}
}

func (s Statistic) Average() float64 {
	return s.Sum / float64(s.Count)
}

// Key represents the identity of a measurement used for evaluating
// an algorithm.
type Key struct {
	// The name of the estimate (or algorithm) that was
	// being evaluated.
	Estimator string
	// The measurement (e.g. Cross Entropy).
	Measurement string
}
