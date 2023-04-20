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

package inputbuffer

import (
	"time"

	changepointspb "go.chromium.org/luci/analysis/internal/changepoints/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// InputBufferSegment is a representation of segments in input buffer.
// It is only use in-memory. It will not be stored in spanner or bigquery.
type InputBufferSegment struct {
	Segment *changepointspb.Segment
	// Start index in the input buffer history.
	StartIndex int
	// End index in the input buffer history.
	EndIndex int
	// Counts the statistics of the segment.
	// Note that this includes all verdicts, as opposed to Segment.FinalizedCount
	// which only includes finalized verdicts.
	Counts *changepointspb.Counts
	// The hour the most recent verdict with an unexpected test result
	// was produced.
	// Note that this includes all verdicts, as opposed to Segment.FinalizedCount
	// which only includes finalized verdicts.
	MostRecentUnexpectedResultHourAllVerdicts *timestamppb.Timestamp
}

// SegmentizeInputBuffer generates segments based on the input buffer and
// the changepoints detected.
// history is the input buffer (merged of hot and cold buffer).
// changepointIndices is the indices of the changepoints for history.
func SegmentizeInputBuffer(history []PositionVerdict, changepointIndices []int) []*InputBufferSegment {
	results := []*InputBufferSegment{}
	segmentStartIndex := 0
	for i, changepointIndex := range changepointIndices {
		segmentEndIndex := changepointIndex - 1
		sw := inputBufferSegment(segmentStartIndex, segmentEndIndex, history)
		if i > 0 {
			sw.Segment.HasStartChangepoint = true
		}

		results = append(results, sw)
		segmentStartIndex = segmentEndIndex + 1
	}
	// Add the last segment.
	if segmentStartIndex < len(history) {
		sw := inputBufferSegment(segmentStartIndex, len(history)-1, history)
		if len(results) > 0 {
			sw.Segment.HasStartChangepoint = true
		}
		results = append(results, sw)
	}
	return results
}

func inputBufferSegment(startIndex, endIndex int, history []PositionVerdict) *InputBufferSegment {
	return &InputBufferSegment{
		StartIndex: startIndex,
		EndIndex:   endIndex,
		Segment: &changepointspb.Segment{
			State:         changepointspb.SegmentState_ACTIVE,
			StartPosition: int64(history[startIndex].CommitPosition),
			EndPosition:   int64(history[endIndex].CommitPosition),
			StartHour:     timestamppb.New(history[startIndex].Hour),
			EndHour:       timestamppb.New(history[endIndex].Hour),
			// TODO (nqmtuan): Set confidence interval.
		},
		Counts: segmentCounts(startIndex, endIndex, history),
		MostRecentUnexpectedResultHourAllVerdicts: mostRecentUnexpectedResultHour(startIndex, endIndex, history),
	}
}

// EvictSegments evicts segments from the input buffer.
// A segment will be evicted if:
//  1. It is a finalized segment. In such case, it will be fully evicted.
//  2. It is a finalizing segment. In such case, it will be partially evicted.
//
// Returns the list of evicted segments, and the list of remaining segments.
// Note: The StartIndex and EndIndex of inputSegments will be modified.
func (ib *InputBuffer) EvictSegments(inputSegments []*InputBufferSegment) (evicted []*changepointspb.Segment, remaining []*InputBufferSegment) {
	evictedSegments := []*changepointspb.Segment{}
	remainingSegments := []*InputBufferSegment{}
	offset := 0
	for _, inSeg := range inputSegments {
		// Offset the start and end indices due to previously evicted segments.
		inSeg.EndIndex -= offset
		inSeg.StartIndex -= offset
		// If the segment is finalized.
		if ib.isSegmentFinalized(inSeg) {
			seg := ib.evictFinalizedSegment(inSeg)
			evictedSegments = append(evictedSegments, seg)
			offset += (inSeg.EndIndex - inSeg.StartIndex + 1)
			continue
		}
		// Check if the segment is finalizing.
		// There can only be at most 1 finalizing segment.
		shouldEvict, endPos := ib.EvictionRange()
		if shouldEvict {
			evicted, remaining := ib.evictFinalizingSegment(endPos, inSeg)
			evictedSegments = append(evictedSegments, evicted)
			remainingSegments = append(remainingSegments, remaining)
			offset += (endPos - inSeg.StartIndex + 1)
			continue
		}
		// Active segments.
		remainingSegments = append(remainingSegments, inSeg)
	}
	return evictedSegments, remainingSegments
}

// isSegmentFinalized returns true if the segment is finalized, i.e.
// the end of the segment is beyond the half-way point of the buffer.
// It means not much refinement can be made to the segment.
func (ib *InputBuffer) isSegmentFinalized(seg *InputBufferSegment) bool {
	capacity := ib.HotBufferCapacity + ib.ColdBufferCapacity
	return (ib.Size() - seg.EndIndex) >= (capacity / 2)
}

// evictFinalizedSegment removes all verdicts of segment from input buffer.
// This has an assumption that the segment verdicts are at the beginning
// of the hot and cold buffers.
// Returns a segment containing the information about the verdicts being evicted.
func (ib *InputBuffer) evictFinalizedSegment(seg *InputBufferSegment) *changepointspb.Segment {
	for i, v := range ib.HotBuffer.Verdicts {
		if v.CommitPosition > int(seg.Segment.EndPosition) {
			ib.HotBuffer.Verdicts = ib.HotBuffer.Verdicts[i:]
			break
		}
	}
	for i, v := range ib.ColdBuffer.Verdicts {
		if v.CommitPosition > int(seg.Segment.EndPosition) {
			if i > 0 {
				ib.IsColdBufferDirty = true
			}
			ib.ColdBuffer.Verdicts = ib.ColdBuffer.Verdicts[i:]
			break
		}
	}
	result := seg.Segment
	result.State = changepointspb.SegmentState_FINALIZED
	result.FinalizedCounts = seg.Counts
	return result
}

// evictFinalizingSegment evicts part of the finalizing segment when an
// overflow occurs.
// Note that an overflow can only occur after a compaction from the hot buffer
// to the cold buffer (i.e. the hot buffer is empty and the cold buffer
// overflows).
// Returns evicted and remaining segments.
func (ib *InputBuffer) evictFinalizingSegment(endPos int, seg *InputBufferSegment) (evicted *changepointspb.Segment, remaining *InputBufferSegment) {
	evictedCount := segmentCounts(0, endPos, ib.ColdBuffer.Verdicts)
	remainingCount := segmentCounts(endPos+1, seg.EndIndex, ib.ColdBuffer.Verdicts)
	evictedMostRecentHour := mostRecentUnexpectedResultHour(0, endPos, ib.ColdBuffer.Verdicts)
	remainingMostRecentHour := mostRecentUnexpectedResultHour(endPos+1, seg.EndIndex, ib.ColdBuffer.Verdicts)
	ib.ColdBuffer.Verdicts = ib.ColdBuffer.Verdicts[endPos+1:]
	ib.IsColdBufferDirty = true
	// Evicted segment.
	evicted = &changepointspb.Segment{
		State:                          changepointspb.SegmentState_FINALIZING,
		FinalizedCounts:                evictedCount,
		HasStartChangepoint:            seg.Segment.HasStartChangepoint,
		StartPosition:                  seg.Segment.StartPosition,
		StartHour:                      seg.Segment.StartHour,
		MostRecentUnexpectedResultHour: evictedMostRecentHour,
	}
	evicted.State = changepointspb.SegmentState_FINALIZING
	evicted.FinalizedCounts = evictedCount

	// Remaining segment.
	remaining = &InputBufferSegment{
		StartIndex: 0,
		EndIndex:   seg.EndIndex - endPos - 1,
		Counts:     remainingCount,
		Segment: &changepointspb.Segment{
			State:       changepointspb.SegmentState_ACTIVE,
			EndPosition: seg.Segment.EndPosition,
			EndHour:     seg.Segment.EndHour,
		},
		MostRecentUnexpectedResultHourAllVerdicts: remainingMostRecentHour,
	}

	return evicted, remaining
}

// segmentCount counts the statistics of segment from startIndex to endIndex in
// the input buffer history.
func segmentCounts(startIndex int, endIndex int, history []PositionVerdict) *changepointspb.Counts {
	counts := &changepointspb.Counts{}
	for i := startIndex; i <= endIndex; i++ {
		counts.TotalVerdicts++
		verdict := history[i]
		if verdict.IsSimpleExpected {
			counts.TotalRuns++
			counts.TotalResults++
		} else {
			verdictHasExpectedResults := false
			verdictHasUnexpectedResults := false
			for _, run := range verdict.Details.Runs {
				if run.IsDuplicate {
					continue
				}
				counts.TotalRuns++
				counts.TotalResults += int64(run.ExpectedResultCount + run.UnexpectedResultCount)
				counts.UnexpectedResults += int64(run.UnexpectedResultCount)

				// flaky run.
				isFlakyRun := run.ExpectedResultCount > 0 && run.UnexpectedResultCount > 0
				if isFlakyRun {
					counts.FlakyRuns++
				}
				// unexpected unretried run.
				isUnexpectedUnretried := run.UnexpectedResultCount == 1 && run.ExpectedResultCount == 0
				if isUnexpectedUnretried {
					counts.UnexpectedUnretriedRuns++
				}
				// unexpected after retries run.
				isUnexpectedAfterRetries := run.UnexpectedResultCount > 1 && run.ExpectedResultCount == 0
				if isUnexpectedAfterRetries {
					counts.UnexpectedAfterRetryRuns++
				}
				verdictHasExpectedResults = verdictHasExpectedResults || (run.ExpectedResultCount > 0)
				verdictHasUnexpectedResults = verdictHasUnexpectedResults || (run.UnexpectedResultCount > 0)
			}
			if verdictHasUnexpectedResults && !verdictHasExpectedResults {
				counts.UnexpectedVerdicts++
			}
			if verdictHasUnexpectedResults && verdictHasExpectedResults {
				counts.FlakyVerdicts++
			}
		}
	}
	return counts
}

// mostRecentUnexpectedResultHour return the hours for the most recent
// verdict that contains unexpected result.
func mostRecentUnexpectedResultHour(startIndex int, endIndex int, history []PositionVerdict) *timestamppb.Timestamp {
	latest := time.Unix(0, 0)
	found := false
	// history is sorted by commit position, not hour, so we need to do a loop.
	for index := startIndex; index <= endIndex; index++ {
		pv := history[index]
		for _, run := range pv.Details.Runs {
			if run.IsDuplicate {
				continue
			}
			if run.UnexpectedResultCount > 0 {
				if pv.Hour.Unix() > latest.Unix() {
					latest = pv.Hour
					found = true
				}
				break
			}
		}
	}
	if !found {
		return nil
	}
	return timestamppb.New(latest)
}
