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

package changepoints

import (
	"time"

	"go.chromium.org/luci/analysis/internal/changepoints/inputbuffer"
	changepointspb "go.chromium.org/luci/analysis/internal/changepoints/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// SegmentWrapper is an internally-used wrapper for segments, together with
// their position in the input buffer.
type SegmentWrapper struct {
	Segment    *changepointspb.Segment
	StartIndex int
	EndIndex   int
	// IsPartial represents if there is another part of the segment in the
	// finalizing segment of the output buffer.
	// It suggests we may need to combine the 2 segments to get the complete
	// information.
	IsPartial bool
	// Indicates whether a segment should be evicted (either fully or partially)
	// from input buffer.
	// If it is a finalized segment, this should be true.
	// If it is an active segment, this should be false.
	// If it is a finalizing segment, it may be true or false.
	ShouldBeEvicted bool
	// If ShouldBeEvicted, the eviction range should be [StartIndex, EvictionEndIndex]
	// (inclusively).
	EvictionEndIndex int
}

// BreakToSegments breaks the history into segments, based on the changepoint
// detected.
// tvb is the TestVariantBranch in consideration.
// history is the input buffer (merged of hot and cold buffer).
// changepointIndices is the indices of the changepoints for history.
// We only store segments with finalizing or finalized state in datastore,
// but for bigquery exporter, we need all the segments.
func BreakToSegments(tvb *TestVariantBranch, history []inputbuffer.PositionVerdict, changepointIndices []int) []*SegmentWrapper {
	// Segments only have start and end commit positions now.
	segmentWrappers := toSegmentWrappers(tvb, history, changepointIndices)

	// Set the correct segment state for the segments.
	updateSegmentState(tvb, segmentWrappers)

	// Update the eviction range.
	updateEvictionRange(tvb, segmentWrappers)

	// Update the counts and finalized counts for the segments.
	updateSegmentCounts(tvb, segmentWrappers, history)

	// Update segment start/end positions and hours.
	updateSegmentPositionAndHour(tvb, segmentWrappers, history)

	// Update the confidence interval.
	updateSegmentConfidenceInterval(tvb, segmentWrappers, history)

	// Update the recent unexpected result hour.
	updateRecentUnexpectedResultHour(tvb, segmentWrappers, history)
	return segmentWrappers
}

func updateRecentUnexpectedResultHour(tvb *TestVariantBranch, sws []*SegmentWrapper, history []inputbuffer.PositionVerdict) {
	for _, sw := range sws {
		// Set MostRecentUnexpectedResultHourAllVerdicts.
		latest := mostRecentUnexpectedResultHour(sw.StartIndex, sw.EndIndex, history)
		if sw.IsPartial {
			if tvb.FinalizingSegment.GetMostRecentUnexpectedResultHour() != nil && latest.Unix() < tvb.FinalizingSegment.GetMostRecentUnexpectedResultHour().AsTime().Unix() {
				latest = tvb.FinalizingSegment.GetMostRecentUnexpectedResultHour().AsTime()
			}
		}
		if latest.Unix() != 0 {
			sw.Segment.MostRecentUnexpectedResultHourAllVerdicts = timestamppb.New(latest)
		}

		// Set MostRecentUnexpectedResultHour.
		if sw.ShouldBeEvicted {
			latestEvictHour := mostRecentUnexpectedResultHour(sw.StartIndex, sw.EvictionEndIndex, history)
			if sw.IsPartial {
				if tvb.FinalizingSegment.GetMostRecentUnexpectedResultHour() != nil && latestEvictHour.Unix() < tvb.FinalizingSegment.GetMostRecentUnexpectedResultHour().AsTime().Unix() {
					latestEvictHour = tvb.FinalizingSegment.GetMostRecentUnexpectedResultHour().AsTime()
				}
			}
			if latestEvictHour.Unix() != 0 {
				sw.Segment.MostRecentUnexpectedResultHour = timestamppb.New(latestEvictHour)
			}
		}
	}
}

func updateSegmentPositionAndHour(tvb *TestVariantBranch, sws []*SegmentWrapper, history []inputbuffer.PositionVerdict) {
	for i, sw := range sws {
		if sw.IsPartial {
			// Start position should follow the partial segment in output buffer.
			sw.Segment.HasStartChangepoint = tvb.FinalizingSegment.HasStartChangepoint
			sw.Segment.StartPosition = tvb.FinalizingSegment.StartPosition
			sw.Segment.StartHour = tvb.FinalizingSegment.StartHour
		} else {
			// Segment has start change point if it has a previous segment.
			hasStartChangepoint := (i > 0) || (len(tvb.FinalizedSegments.GetSegments()) > 0)
			if hasStartChangepoint {
				sw.Segment.HasStartChangepoint = true
				sw.Segment.StartPosition = int64(history[sw.StartIndex].CommitPosition)
				sw.Segment.StartHour = timestamppb.New(history[sw.StartIndex].Hour)
			}
		}
		sw.Segment.EndPosition = int64(history[sw.EndIndex].CommitPosition)
		sw.Segment.EndHour = timestamppb.New(history[sw.EndIndex].Hour)
	}
}

func updateSegmentCounts(tvb *TestVariantBranch, sws []*SegmentWrapper, history []inputbuffer.PositionVerdict) {
	for _, sw := range sws {
		totalCounts := segmentCount(sw.StartIndex, sw.EndIndex, history)

		// If the segment is a partial segment, then combine it with the segment
		// in the output buffer.
		if sw.IsPartial {
			totalCounts = addCounts(totalCounts, tvb.FinalizingSegment.FinalizedCounts)
		}

		sw.Segment.Counts = totalCounts

		// A finalized segment should have all counts finalized.
		// An active segment will not have any finalized counts.
		if sw.Segment.State == changepointspb.SegmentState_FINALIZED {
			sw.Segment.FinalizedCounts = totalCounts
		}

		// Handling finalizing segment.
		if sw.Segment.State == changepointspb.SegmentState_FINALIZING {
			evict, endIndex := tvb.InputBuffer.EvictionRange()
			finalizedCount := &changepointspb.Counts{}
			if evict {
				// Count the soon-to-be-evicted verdicts.
				finalizedCount = segmentCount(sw.StartIndex, endIndex, history)
			}
			// We need to combined it with the finalized count of the finalizing
			// segment in the output buffer if neccesary.
			if sw.IsPartial {
				finalizedCount = addCounts(finalizedCount, tvb.FinalizingSegment.FinalizedCounts)
			}
			sw.Segment.FinalizedCounts = finalizedCount
		}
	}
}

func updateSegmentState(tvb *TestVariantBranch, sws []*SegmentWrapper) {
	previousState := changepointspb.SegmentState_SEGMENT_STATE_UNSPECIFIED
	if len(tvb.FinalizedSegments.GetSegments()) > 0 {
		previousState = changepointspb.SegmentState_FINALIZED
	}
	for _, sw := range sws {
		state := segmentState(tvb, sw, previousState)
		sw.Segment.State = state
		previousState = state
	}
}

func updateEvictionRange(tvb *TestVariantBranch, sws []*SegmentWrapper) {
	for _, sw := range sws {
		if sw.Segment.State == changepointspb.SegmentState_FINALIZED {
			sw.ShouldBeEvicted = true
			sw.EvictionEndIndex = sw.EndIndex
		}
		if sw.Segment.State == changepointspb.SegmentState_FINALIZING {
			shouldEvict, evictEndIndex := tvb.InputBuffer.EvictionRange()
			if shouldEvict && sw.StartIndex <= evictEndIndex {
				sw.ShouldBeEvicted = true
				// We don't check for sw.EndIndex because if sw.EndIndex<evictEndIndex,
				// the segment should be finalized.
				sw.EvictionEndIndex = evictEndIndex
			}
		}
	}
}

func updateSegmentConfidenceInterval(tvb *TestVariantBranch, sws []*SegmentWrapper, history []inputbuffer.PositionVerdict) {
	// TODO(nqmtuan): Run confidence interval for segments.
}

func toSegmentWrappers(tvb *TestVariantBranch, history []inputbuffer.PositionVerdict, changepointIndices []int) []*SegmentWrapper {
	results := []*SegmentWrapper{}
	segmentStartIndex := 0
	for i, changepointIndex := range changepointIndices {
		segmentEndIndex := changepointIndex - 1
		sw := &SegmentWrapper{
			StartIndex: segmentStartIndex,
			EndIndex:   segmentEndIndex,
			Segment: &changepointspb.Segment{
				StartPosition: int64(history[segmentStartIndex].CommitPosition),
				EndPosition:   int64(history[segmentEndIndex].CommitPosition),
			},
		}

		if i == 0 && tvb.FinalizingSegment != nil {
			sw.IsPartial = true
		}

		results = append(results, sw)
		segmentStartIndex = segmentEndIndex + 1
	}
	// Add the last segment.
	if segmentStartIndex < len(history) {
		results = append(results, &SegmentWrapper{
			StartIndex: segmentStartIndex,
			EndIndex:   len(history) - 1,
			Segment: &changepointspb.Segment{
				StartPosition: int64(history[segmentStartIndex].CommitPosition),
				EndPosition:   int64(history[len(history)-1].CommitPosition),
			},
		})
	}
	return results
}

// SegmentCount counts the statistics of segment from startIndex to endIndex.
func segmentCount(startIndex int, endIndex int, history []inputbuffer.PositionVerdict) *changepointspb.Counts {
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

func addCounts(count1 *changepointspb.Counts, count2 *changepointspb.Counts) *changepointspb.Counts {
	return &changepointspb.Counts{
		TotalResults:             count1.TotalResults + count2.TotalResults,
		UnexpectedResults:        count1.UnexpectedResults + count2.UnexpectedResults,
		TotalRuns:                count1.TotalRuns + count2.TotalRuns,
		UnexpectedUnretriedRuns:  count1.UnexpectedUnretriedRuns + count2.UnexpectedUnretriedRuns,
		UnexpectedAfterRetryRuns: count1.UnexpectedAfterRetryRuns + count2.UnexpectedAfterRetryRuns,
		FlakyRuns:                count1.FlakyRuns + count2.FlakyRuns,
		TotalVerdicts:            count1.TotalVerdicts + count2.TotalVerdicts,
		UnexpectedVerdicts:       count1.UnexpectedVerdicts + count2.UnexpectedVerdicts,
		FlakyVerdicts:            count1.FlakyVerdicts + count2.FlakyVerdicts,
	}
}

func segmentState(tvb *TestVariantBranch, sw *SegmentWrapper, previousState changepointspb.SegmentState) changepointspb.SegmentState {
	if previousState == changepointspb.SegmentState_ACTIVE || previousState == changepointspb.SegmentState_FINALIZING {
		return changepointspb.SegmentState_ACTIVE
	}
	length := tvb.InputBuffer.Size()
	capacity := tvb.InputBuffer.HotBufferCapacity + tvb.InputBuffer.ColdBufferCapacity
	// vacantCount counts how many positions in the buffer are vacant.
	vacantCount := capacity - length
	// If the end of the segment is beyond the half-way point of the buffer.
	// It means not much refinement can be made to the segment, and the segment
	// can be considered finalized.
	overHalf := (vacantCount + sw.EndIndex + 1) < (capacity / 2)
	if overHalf {
		return changepointspb.SegmentState_FINALIZED
	}

	// A segment is finalizing if its start position is fixed.
	// This can happen if  the segment before it is a finalized segment.
	if previousState == changepointspb.SegmentState_FINALIZED {
		return changepointspb.SegmentState_FINALIZING
	}

	// A segment can also be a finalizing segment if it is the first segment
	// in the input buffer, and there is a finalizing segment in the output
	// buffer. It means it will be the "continuation" of the segment in the
	// output buffer.
	if sw.IsPartial {
		return changepointspb.SegmentState_FINALIZING
	}

	// Check if the start position has gone out of capacity.
	// If this is the case, then it is also a finalizing segment.
	shouldEvict, evictEndIndex := tvb.InputBuffer.EvictionRange()
	if shouldEvict && sw.StartIndex <= evictEndIndex {
		return changepointspb.SegmentState_FINALIZING
	}

	return changepointspb.SegmentState_ACTIVE
}

// mostRecentUnexpectedResultHour return the hours for the most recent
// verdict that contains unexpected result.
// It will return Unix time 0 if there is no such verdict.
func mostRecentUnexpectedResultHour(startIndex int, endIndex int, history []inputbuffer.PositionVerdict) time.Time {
	latest := time.Unix(0, 0)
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
				}
				break
			}
		}
	}
	return latest
}
