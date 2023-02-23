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

package history

import (
	"testing"
	"time"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/analysis/internal/span"
)

func TestCompress(t *testing.T) {
	Convey("Compact", t, func() {
		// 1999 verdicts as 908 positions.
		exampleHistory := HistoryFromPositions(positions)
		Convey("SerializePositionsAbsolute", func() {
			c := SerializePositionsAbsolute(exampleHistory)
			So(len(c), ShouldEqual, 4214)
		})
		Convey("SerializePositionsAbsolute + ZStd", func() {
			c := SerializePositionsAbsolute(exampleHistory)
			c = span.Compress(c)
			So(len(c), ShouldEqual, 2678)
		})
		Convey("SerializePositions", func() {
			c := SerializePositions(exampleHistory)
			So(len(c), ShouldEqual, 2396)
		})
		Convey("SerializePositions + ZStd", func() {
			c := SerializePositions(exampleHistory)
			c = span.Compress(c)

			So(len(c), ShouldEqual, 948)
		})
		Convey("SerializeSegments", func() {
			segments := SegmentsFromPositions(exampleHistory)
			flattenedSegments := append([]Segment{}, segments[:200]...)
			flattenedSegments = append(flattenedSegments, CombineSegments(segments[200:])...)

			c := SerializeSegments(flattenedSegments)
			So(len(c), ShouldEqual, 1339)
		})
		Convey("SerializeSegments + ZStd", func() {
			segments := SegmentsFromPositions(exampleHistory)
			flattenedSegments := append([]Segment{}, segments[:200]...)
			flattenedSegments = append(flattenedSegments, CombineSegments(segments[200:])...)

			c := SerializeSegments(flattenedSegments)
			c = span.Compress(c)
			So(len(c), ShouldEqual, 608)
		})
		exampleVerdicts := PositionVerdicts(positions, positionTimes)
		Convey("SerializePositionVerdicts", func() {
			c := SerializePositionVerdicts(exampleVerdicts)
			So(len(c), ShouldEqual, 4467)
		})
		Convey("SerializePositionVerdicts + ZStd", func() {
			c := SerializePositionVerdicts(exampleVerdicts)
			c = span.Compress(c)
			So(len(c), ShouldEqual, 1167)
		})
	})
	Convey("Sparse", t, func() {
		// 1100 verdicts as 1100 positions.
		exampleHistory := HistoryFromPositions(sparsePositions)
		Convey("SerializePositionsAbsolute", func() {
			c := SerializePositionsAbsolute(exampleHistory)
			So(len(c), ShouldEqual, 4714)
		})
		Convey("SerializePositionsAbsolute + ZStd", func() {
			c := SerializePositionsAbsolute(exampleHistory)
			c = span.Compress(c)
			So(len(c), ShouldEqual, 2786)
		})
		Convey("SerializePositions", func() {
			c := SerializePositions(exampleHistory)
			So(len(c), ShouldEqual, 2514)
		})
		Convey("SerializePositions + ZStd", func() {
			c := SerializePositions(exampleHistory)
			c = span.Compress(c)
			So(len(c), ShouldEqual, 812)
		})
		Convey("SerializeSegments", func() {
			segments := SegmentsFromPositions(exampleHistory)
			flattenedSegments := append([]Segment{}, segments[:200]...)
			flattenedSegments = append(flattenedSegments, CombineSegments(segments[200:])...)

			c := SerializeSegments(flattenedSegments)
			So(len(c), ShouldEqual, 972)
		})
		Convey("SerializeSegments + ZStd", func() {
			segments := SegmentsFromPositions(exampleHistory)
			flattenedSegments := append([]Segment{}, segments[:200]...)
			flattenedSegments = append(flattenedSegments, CombineSegments(segments[200:])...)

			c := SerializeSegments(flattenedSegments)
			c = span.Compress(c)
			So(len(c), ShouldEqual, 420)
		})

		exampleVerdicts := PositionVerdicts(sparsePositions, sparseTimes)
		Convey("SerializePositionVerdicts", func() {
			c := SerializePositionVerdicts(exampleVerdicts)
			So(len(c), ShouldEqual, 2462)
		})
		Convey("SerializePositionVerdicts + ZStd", func() {
			c := SerializePositionVerdicts(exampleVerdicts)
			c = span.Compress(c)
			So(len(c), ShouldEqual, 942)
		})
	})
	Convey("Combined", t, func() {
		combinedPositions := make([]int, len(sparsePositions)+len(positions))
		combinedTimes := make([]string, len(sparsePositions)+len(positions))
		copy(combinedPositions, sparsePositions)
		copy(combinedTimes, sparseTimes)
		for i := 0; i < len(positions); i++ {
			combinedPositions[len(sparsePositions)+i] = positions[i] + 4000
			combinedTimes[len(sparsePositions)+i] = positionTimes[i]
		}

		// 1100+1999 verdicts as 1100+908 positions.
		exampleHistory := HistoryFromPositions(combinedPositions)
		Convey("SerializePositionsAbsolute", func() {
			c := SerializePositionsAbsolute(exampleHistory)
			So(len(c), ShouldEqual, 8926)
		})
		Convey("SerializePositionsAbsolute + ZStd", func() {
			c := SerializePositionsAbsolute(exampleHistory)
			c = span.Compress(c)
			So(len(c), ShouldEqual, 5604)
		})
		Convey("SerializePositions", func() {
			c := SerializePositions(exampleHistory)
			So(len(c), ShouldEqual, 4907)
		})
		Convey("SerializePositions + ZStd", func() {
			c := SerializePositions(exampleHistory)
			c = span.Compress(c)
			So(len(c), ShouldEqual, 1713)
		})
		Convey("SerializeSegments", func() {
			segments := SegmentsFromPositions(exampleHistory)
			flattenedSegments := append([]Segment{}, segments[:200]...)
			flattenedSegments = append(flattenedSegments, CombineSegments(segments[200:])...)

			c := SerializeSegments(flattenedSegments)
			So(len(c), ShouldEqual, 2010)
		})
		Convey("SerializeSegments + ZStd", func() {
			segments := SegmentsFromPositions(exampleHistory)
			flattenedSegments := append([]Segment{}, segments[:200]...)
			flattenedSegments = append(flattenedSegments, CombineSegments(segments[200:])...)

			c := SerializeSegments(flattenedSegments)
			c = span.Compress(c)
			So(len(c), ShouldEqual, 807)
		})

		exampleVerdicts := PositionVerdicts(combinedPositions, combinedTimes)
		Convey("SerializePositionVerdicts", func() {
			c := SerializePositionVerdicts(exampleVerdicts)
			So(len(c), ShouldEqual, 6924)
		})
		Convey("SerializePositionVerdicts + ZStd", func() {
			c := SerializePositionVerdicts(exampleVerdicts)
			c = span.Compress(c)
			So(len(c), ShouldEqual, 2064)
		})
		Convey("SerializePositionVerdicts [first 100]", func() {
			c := SerializePositionVerdicts(exampleVerdicts[:100])
			So(len(c), ShouldEqual, 229)
		})
		Convey("SerializePositionVerdicts + ZStd [first 100]", func() {
			c := SerializePositionVerdicts(exampleVerdicts[:100])
			c = span.Compress(c)
			So(len(c), ShouldEqual, 161)
		})
	})
}

func BenchmarkEncoding(b *testing.B) {
	b.StopTimer()
	combinedPositions := make([]int, len(sparsePositions)+len(positions))
	combinedTimes := make([]string, len(sparsePositions)+len(positions))
	copy(combinedPositions, sparsePositions)
	copy(combinedTimes, sparseTimes)
	for i := 0; i < len(positions); i++ {
		combinedPositions[len(sparsePositions)+i] = positions[i] + 4000
		combinedTimes[len(sparsePositions)+i] = positionTimes[i]
	}
	exampleVerdicts := PositionVerdicts(combinedPositions, combinedTimes)

	b.StartTimer()

	for i := 0; i < b.N; i++ {
		// 30 microseconds.
		c := SerializePositionVerdicts(exampleVerdicts)
		// 100 microseconds.
		span.Compress(c)
	}
}

func SegmentsFromPositions(ps []Position) []Segment {
	result := make([]Segment, 0, len(ps))
	for _, p := range ps {
		result = append(result, SegmentForPosition(p))
	}
	return result
}

func HistoryFromPositions(positions []int) []Position {
	var result []Position
	var nextVerdict Position
	for i, position := range positions {
		if nextVerdict.Position != position {
			if nextVerdict.SimpleExpectedCount > 0 || len(nextVerdict.OtherVerdicts) > 0 {
				result = append(result, nextVerdict)
			}
			nextVerdict.Position = position
			nextVerdict.SimpleExpectedCount = 0
			nextVerdict.OtherVerdicts = nil
		}
		if i%100 == 5 || i%100 == 52 || i%100 == 68 {
			nextVerdict.OtherVerdicts = append(nextVerdict.OtherVerdicts, Verdict{
				Runs: []Run{
					{Unexpected: 0, Expected: 1},
					{Unexpected: 0, Expected: 1},
				},
			})
		} else if i%100 == 9 {
			nextVerdict.OtherVerdicts = append(nextVerdict.OtherVerdicts, Verdict{
				Runs: []Run{
					{Unexpected: 4, Expected: 0},
					{Unexpected: 3, Expected: 1},
				},
			})
		} else if i%100 == 49 {
			nextVerdict.OtherVerdicts = append(nextVerdict.OtherVerdicts, Verdict{
				Runs: []Run{
					{Unexpected: 4, Expected: 0},
				},
			})
		} else {
			nextVerdict.SimpleExpectedCount += 1
		}
	}
	if nextVerdict.SimpleExpectedCount > 0 || len(nextVerdict.OtherVerdicts) > 0 {
		result = append(result, nextVerdict)
	}
	return result
}

func PositionVerdicts(positions []int, timestamps []string) []PositionVerdict {
	if len(positions) != len(timestamps) {
		panic("mismatched arrays")
	}
	var result []PositionVerdict
	for i, position := range positions {
		ts, err := time.Parse("2006-01-02 15:04:05.999999 MST", timestamps[i])
		if err != nil {
			panic(err)
		}
		if i%100 == 5 || i%100 == 52 || i%100 == 68 {
			result = append(result, PositionVerdict{
				Position: position,
				Hour:     ts.Truncate(time.Hour),
				Verdict: Verdict{Runs: []Run{
					{Unexpected: 0, Expected: 1},
					{Unexpected: 0, Expected: 1},
				}},
			})
		} else if i%100 == 9 {
			result = append(result, PositionVerdict{
				Position: position,
				Hour:     ts.Truncate(time.Hour),
				Verdict: Verdict{Runs: []Run{
					{Unexpected: 4, Expected: 0},
					{Unexpected: 3, Expected: 1},
				}},
			})
		} else if i%100 == 49 {
			result = append(result, PositionVerdict{
				Position: position,
				Hour:     ts.Truncate(time.Hour),
				Verdict: Verdict{Runs: []Run{
					{Unexpected: 4, Expected: 0},
				}},
			})
		} else {
			result = append(result, PositionVerdict{
				Position: position,
				Hour:     ts.Truncate(time.Hour),
				IsSimple: true,
			})
		}
	}
	return result
}
