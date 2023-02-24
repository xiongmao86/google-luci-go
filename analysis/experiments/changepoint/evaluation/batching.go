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

type Batch struct {
	// Inclusive lower bound of indicies included in the batch.
	StartIndex int
	// Exclusive upper bound of indicies included in the batch.
	EndIndex int
}

func DefineBatches(itemCount, batchSize int) []Batch {
	var results []Batch
	batchCount := (itemCount + (batchSize - 1)) / batchSize
	for i := 0; i < batchCount; i++ {
		start := i * batchSize     // inclusive
		end := (i + 1) * batchSize // exclusive
		if end > itemCount {
			end = itemCount
		}
		results = append(results, Batch{StartIndex: start, EndIndex: end})
	}
	return results
}
