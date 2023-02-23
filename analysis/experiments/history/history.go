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
	"encoding/binary"
	"time"
)

type Run struct {
	// Expected non-skipped results.
	Expected int
	// Unexpected non-skipped results.
	Unexpected int
}

type PositionVerdict struct {
	Position int
	Hour     time.Time
	IsSimple bool
	Verdict  Verdict
}

type Verdict struct {
	Runs []Run
}

type Position struct {
	Position            int
	SimpleExpectedCount int       // ~ 97% of verdicts
	OtherVerdicts       []Verdict // ~ 3% of verdicts
}

type Segment struct {
	StartPosition       int
	EndPosition         int
	SimpleExpectedCount int
	OtherVerdicts       []Verdict
}

func CombineSegments(segments []Segment) []Segment {
	var result []Segment

	hasOpenSegment := false
	var openSegment Segment
	for _, segment := range segments[1:] {
		if hasOpenSegment {
			if len(segment.OtherVerdicts) == 0 {
				// Extend the open segment.
				openSegment.EndPosition = segment.EndPosition
				openSegment.SimpleExpectedCount += segment.SimpleExpectedCount
			} else {
				// Close the open segment.
				result = append(result, openSegment)
				hasOpenSegment = false

				// Add the current segment.
				result = append(result, segment)
			}
		} else {
			if len(segment.OtherVerdicts) == 0 {
				// Create an open segment.
				hasOpenSegment = true
				openSegment = segment
			} else {
				// Add the current segment.
				result = append(result, segment)
			}
		}
	}
	if hasOpenSegment {
		result = append(result, openSegment)
	}
	return result
}

func SegmentForPosition(p Position) Segment {
	return Segment{
		StartPosition:       p.Position,
		EndPosition:         p.Position,
		SimpleExpectedCount: p.SimpleExpectedCount,
		OtherVerdicts:       p.OtherVerdicts,
	}
}

// A keep-it-simple-stupid encoding. This is not that space
// efficient owing to the use of absolute positions, which
// ZStd does not seem to compress well.
func SerializePositionsAbsolute(positions []Position) []byte {
	result := make([]byte, 0, 1000)
	result = binary.AppendUvarint(result, uint64(len(positions)))
	for _, v := range positions {
		result = binary.AppendUvarint(result, uint64(v.Position))

		count := uint64(v.SimpleExpectedCount) << 4
		hasComplexResults := len(v.OtherVerdicts) > 0
		if hasComplexResults {
			count |= 1
		}

		result = binary.AppendUvarint(result, count)

		if hasComplexResults {
			result = AppendVerdicts(v.OtherVerdicts, result)
		}
	}
	return result
}

// An earlier version of the encoding that did not incorporate
// the hour a verdict was produced.
func SerializePositions(positions []Position) []byte {
	result := make([]byte, 0, 1000)
	result = binary.AppendUvarint(result, uint64(len(positions)))
	for i, v := range positions {
		delta := v.Position
		if i > 0 {
			delta -= positions[i-1].Position
		}
		result = binary.AppendUvarint(result, uint64(delta))

		count := uint64(v.SimpleExpectedCount) << 4
		hasComplexResults := len(v.OtherVerdicts) > 0
		if hasComplexResults {
			count |= 1
		}
		result = binary.AppendUvarint(result, count)

		if hasComplexResults {
			result = AppendVerdicts(v.OtherVerdicts, result)
		}
	}
	return result
}

// The encoding stipulated in go/luci-test-variant-analysis-design.
func SerializePositionVerdicts(positions []PositionVerdict) []byte {
	result := make([]byte, 0, 10000)
	result = binary.AppendUvarint(result, uint64(len(positions)))

	var lastPosition uint64
	var lastHourNumber int64
	for _, v := range positions {
		deltaPosition := uint64(v.Position) - lastPosition
		deltaPosition = deltaPosition << 1
		if !v.IsSimple {
			deltaPosition |= 1
		}
		result = binary.AppendUvarint(result, deltaPosition)
		lastPosition = uint64(v.Position)

		if !v.IsSimple {
			result = AppendVerdict(v.Verdict, result)
		}

		hourNumber := v.Hour.Unix() / 3600
		result = binary.AppendVarint(result, hourNumber-lastHourNumber)
		lastHourNumber = hourNumber
	}
	return result
}

// Segment-wise encoding. This compresses better but there are
// complexities trying to calculate changepoint confidence intervals
// with this approach.
func SerializeSegments(segments []Segment) []byte {
	result := make([]byte, 0, 1000)
	result = binary.AppendUvarint(result, uint64(len(segments)))
	lastEndPosition := 0
	for _, s := range segments {
		result = AppendSegment(s, lastEndPosition, result)
		lastEndPosition = s.EndPosition
	}
	return result
}

func AppendSegment(s Segment, lastEndPosition int, result []byte) []byte {
	delta := s.StartPosition - lastEndPosition
	result = binary.AppendUvarint(result, uint64(delta))

	isSegment := s.StartPosition != s.EndPosition
	hasComplexResults := len(s.OtherVerdicts) > 0
	count := uint64(s.SimpleExpectedCount << 4)
	if isSegment {
		count |= (1 << 1)
	}
	if hasComplexResults {
		count |= (1 << 0)
	}
	result = binary.AppendUvarint(result, count)

	if isSegment {
		endDelta := s.EndPosition - s.StartPosition
		result = binary.AppendUvarint(result, uint64(endDelta))
	}
	if hasComplexResults {
		result = AppendVerdicts(s.OtherVerdicts, result)
	}
	return result
}

func AppendVerdicts(vs []Verdict, result []byte) []byte {
	result = binary.AppendUvarint(result, uint64(len(vs)))
	for _, v := range vs {
		result = AppendVerdict(v, result)
	}
	return result
}

func AppendVerdict(v Verdict, result []byte) []byte {
	result = binary.AppendUvarint(result, uint64(len(v.Runs)))
	for _, r := range v.Runs {
		result = AppendRun(r, result)
	}
	return result
}

func AppendRun(r Run, result []byte) []byte {
	result = binary.AppendUvarint(result, uint64(r.Expected))
	result = binary.AppendUvarint(result, uint64(r.Unexpected))
	return result
}
