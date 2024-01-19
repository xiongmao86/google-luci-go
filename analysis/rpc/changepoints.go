// Copyright 2024 The LUCI Authors.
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

package rpc

import (
	"context"
	"math"
	"sort"
	"strings"

	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/errors"

	"go.chromium.org/luci/analysis/internal/changepoints"
	"go.chromium.org/luci/analysis/pbutil"
	pb "go.chromium.org/luci/analysis/proto/v1"
)

// TestIDGroupingThreshold is the threshold to partition changepoints by test id.
// TODO: Set this threshold dynamically base on the total number of unique tests in the requested LUCI project and the number of regressions in this period.
// Because the significance of seeing a gap of 64 in test id number depends on the above two factors.
// A possible formula to derive this threshold is (total tests / # of regressions in period) * coefficient.
const TestIDGroupingThreshold = 64

// RegressionRangeOverlapPrecThreshold decides whether two changepoints can be grouped together.
// The regression range overlap percentage is calculated by (# of overlapped commits/# of commits in the narrower regression range).
const RegressionRangeOverlapPrecThreshold = 0.4

type ChangePointClient interface {
	ReadChangepoints(ctx context.Context, project string) ([]*changepoints.ChangepointRow, error)
}

// NewChangepointsServer returns a new pb.ChangepointsServer.
func NewChangepointsServer(changePointClient ChangePointClient) pb.ChangepointsServer {
	return &pb.DecoratedChangepoints{
		// Currently, we only allow Googlers to use this API.
		// In the future, we should have proper ACL check with realms.
		Prelude:  checkAllowedGooglerOnlyPrelude,
		Service:  &changepointsServer{changePointClient: changePointClient},
		Postlude: gRPCifyAndLogPostlude,
	}
}

// changepointsServer implements pb.ChangepointsServer.
type changepointsServer struct {
	changePointClient ChangePointClient
}

// QueryChangepointGroupSummaries groups changepoints in a LUCI project and returns a summary of each group.
func (c *changepointsServer) QueryChangepointGroupSummaries(ctx context.Context, request *pb.QueryChangepointGroupSummariesRequest) (*pb.QueryChangepointGroupSummariesResponse, error) {
	if err := validateQueryChangepointGroupSummariesRequest(request); err != nil {
		return nil, invalidArgumentError(err)
	}
	rows, err := c.changePointClient.ReadChangepoints(ctx, request.Project)
	if err != nil {
		return nil, errors.Annotate(err, "read BigQuery changepoints").Err()
	}
	groups := groupChangepoints(rows)
	fiteredGroups := filterTestVariantBranchWithPredicate(groups, request.Predicate)
	groupSummaries := make([]*pb.ChangepointGroupSummary, 0, len(groups))
	for _, g := range fiteredGroups {
		// Set the mimimum changepoint as the canonical changepoint to represent this group.
		// Note, this canonical changepoint is different from the canonical changepoint used to create the group.
		sort.SliceStable(g, func(i, j int) bool {
			return lessTestVariantBranchChangepoint(rows, i, j)
		})
		canonical := g[0]
		summary := pb.ChangepointGroupSummary{
			CanonicalChangepoint: &pb.Changepoint{
				Project:     canonical.Project,
				TestId:      canonical.TestID,
				VariantHash: canonical.VariantHash,
				RefHash:     canonical.RefHash,
				Ref: &pb.SourceRef{
					System: &pb.SourceRef_Gitiles{
						Gitiles: &pb.GitilesRef{
							Host:    canonical.Ref.Gitiles.Host.String(),
							Project: canonical.Ref.Gitiles.Project.String(),
							Ref:     canonical.Ref.Gitiles.Ref.String(),
						},
					},
				},
				StartHour:                    timestamppb.New(canonical.StartHour),
				StartPositionLowerBound_99Th: canonical.LowerBound99th,
				StartPositionUpperBound_99Th: canonical.UpperBound99th,
				NominalStartPosition:         canonical.NonimalStartPosition,
			},
			Statistics: &pb.ChangepointGroupStatistics{
				Count:              int64(len(g)),
				FailureRateBefore:  aggregateFailureRate(g, func(tvr *changepoints.ChangepointRow) float64 { return tvr.VerdictsFailureRateBefore }),
				FailureRateAfter:   aggregateFailureRate(g, func(tvr *changepoints.ChangepointRow) float64 { return tvr.VerdictsFailureRateAfter }),
				FailureRateCurrent: aggregateFailureRate(g, func(tvr *changepoints.ChangepointRow) float64 { return tvr.VerdictsFailureRateCurrent }),
				FailureRateChange:  aggregateFailureRateChange(g),
			},
		}
		groupSummaries = append(groupSummaries, &summary)
	}
	// Sort the groups in start_hour DESC order. This sort is deterministic given the uniqueness of
	// (test_id, variant_hash, ref_hash, nominal_start_position) for all changepoints.
	sort.Slice(groupSummaries, func(i, j int) bool {
		ti, tj := groupSummaries[i].CanonicalChangepoint, groupSummaries[j].CanonicalChangepoint
		switch {
		case ti.StartHour != tj.StartHour:
			return ti.StartHour.AsTime().After(tj.StartHour.AsTime())
		case ti.TestId != tj.TestId:
			return ti.TestId < tj.TestId
		case ti.VariantHash != tj.VariantHash:
			return ti.VariantHash < tj.VariantHash
		case ti.RefHash != tj.RefHash:
			return ti.RefHash < tj.RefHash
		default:
			return ti.NominalStartPosition > tj.NominalStartPosition
		}
	})
	if len(groupSummaries) > 1000 {
		// Truncate to 1000 groups to avoid overloading the RPC.
		// TODO: remove this and implement pagination.
		return &pb.QueryChangepointGroupSummariesResponse{GroupSummaries: groupSummaries[:1000]}, nil
	}
	return &pb.QueryChangepointGroupSummariesResponse{GroupSummaries: groupSummaries}, nil
}

type failureRateFunc func(*changepoints.ChangepointRow) float64

func aggregateFailureRate(group []*changepoints.ChangepointRow, f failureRateFunc) *pb.ChangepointGroupStatistics_AggregatedFailureRate {
	stats := pb.ChangepointGroupStatistics_AggregatedFailureRate{
		Buckets: &pb.ChangepointGroupStatistics_AggregatedFailureRate_RateBuckets{},
	}
	total := float64(0)
	for _, g := range group {
		rate := f(g)
		total += rate
		switch {
		case rate < 0.05:
			stats.Buckets.CountLess_5Percent += 1
		case rate >= 0.95:
			stats.Buckets.CountAbove_95Percent += 1
		default:
			stats.Buckets.CountAbove_5LessThan_95Percent += 1
		}
	}
	stats.Average = float32(total) / float32(len(group))
	return &stats
}

func aggregateFailureRateChange(group []*changepoints.ChangepointRow) *pb.ChangepointGroupStatistics_RateChangeBuckets {
	bucket := pb.ChangepointGroupStatistics_RateChangeBuckets{}
	for _, g := range group {
		change := g.VerdictsFailureRateAfter - g.VerdictsFailureRateBefore
		switch {
		case change < 0.2:
			bucket.CountIncreased_0To_20Percent += 1
		case change >= 0.5:
			bucket.CountIncreased_50To_100Percent += 1
		default:
			bucket.CountIncreased_20To_50Percent += 1
		}
	}
	return &bucket
}

// groupChangepoints returns a 2D array where each row represent a group of changepoints.
// The grouping result is deterministic, which means same input always results in same groups.
// The groups are generated with the following steps.
//  1. partition changepoints base on test id
//  2. For changepoints in each partition, group base on percentage regression range overlap.
func groupChangepoints(rows []*changepoints.ChangepointRow) [][]*changepoints.ChangepointRow {
	testIDGroups := groupByTestID(rows)
	groups := [][]*changepoints.ChangepointRow{}
	for _, testIDGroup := range testIDGroups {
		groupsForTestID := groupByRegressionRange(testIDGroup)
		groups = append(groups, groupsForTestID...)
	}
	return groups
}

// groupByTestID groups changepoints base on their test id.
// Note that the order of the input changepoints will be modified in this function.
func groupByTestID(rows []*changepoints.ChangepointRow) [][]*changepoints.ChangepointRow {
	sort.SliceStable(rows, func(i, j int) bool {
		return lessTestVariantBranchChangepoint(rows, i, j)
	})
	testIDGroups := [][]*changepoints.ChangepointRow{}
	groupStart := 0
	// Iterate the sorted list of changepoints, and create a split between two adjacent changepoints
	// when the difference of their testIDNum than TestIDGroupingThreshold.
	for groupEnd := 1; groupEnd < len(rows); groupEnd++ {
		if rows[groupEnd].TestIDNum-rows[groupEnd-1].TestIDNum > TestIDGroupingThreshold {
			testIDGroups = append(testIDGroups, rows[groupStart:groupEnd])
			groupStart = groupEnd
		}
	}
	testIDGroups = append(testIDGroups, rows[groupStart:])
	return testIDGroups
}

// groupByRegressionRange groups changepoints base on overlap of 99% confidence interval of start position (aka. Regression range).
// The same test variant branch can only appears once in a group.
// Note that the order of the input changepoints will be modified in this function.
func groupByRegressionRange(rows []*changepoints.ChangepointRow) [][]*changepoints.ChangepointRow {
	type testVariantBranchKey struct {
		TestID      string
		VariantHash string
		RefHash     string
	}
	toTestVariantBranchKey := func(changepoint *changepoints.ChangepointRow) testVariantBranchKey {
		return testVariantBranchKey{
			TestID:      changepoint.TestID,
			VariantHash: changepoint.VariantHash,
			RefHash:     changepoint.RefHash,
		}
	}
	// Sort changepoints by regression range width ASC.
	// Regrssion range width is defined as start_position_upper_bound_99th - start_position_lower_bound_99th.
	// This is to avoid grouping small non-overlapping regressions together because of a canonical changepoint with large regression width.
	// For example,
	// Below is the regression range of 4 changepoints (cp = changepoint).
	// cp1 |-----------------------------------|
	//      cp2|------|  cp3|-----|  cp4|-----|
	// If cp1 is picked as the canonical changepoint, all 4 changepoints will be grouped together.
	// To avoid this, we should always pick changepoint with smaller regression width.
	sort.Slice(rows, func(i, j int) bool {
		wi := rows[i].UpperBound99th - rows[i].LowerBound99th
		wj := rows[j].UpperBound99th - rows[j].LowerBound99th
		if wi != wj {
			return wi < wj
		}
		// This is required to make sure the sort is deterministic when regression range width equal.
		return lessTestVariantBranchChangepoint(rows, i, j)
	})
	groups := [][]*changepoints.ChangepointRow{}
	grouped := make([]bool, len(rows))
	for i := range rows {
		if grouped[i] {
			continue
		}
		// The first encountered ungrouped changepoint is picked as the canonical changepoint.
		// We find other ungrouped changepoints which has overlap greater than the threshold with the canonical changepoint,
		// and group them together with the canonical changepoint.
		// This implies that in each result group, all changepoints satisfy the overlap threshold with the canonical changepoint,
		// but a random pair of changepoints in a group might not satisfy the overlap threshold with each other.
		canonical := rows[i]
		seen := map[testVariantBranchKey]bool{}
		group := []*changepoints.ChangepointRow{canonical}
		seen[toTestVariantBranchKey(canonical)] = true
		for j := i + 1; j < len(rows); j++ {
			if grouped[j] || seen[toTestVariantBranchKey(rows[j])] {
				continue
			}
			overlap := numberOfOverlapCommit(canonical.LowerBound99th, canonical.UpperBound99th, rows[j].LowerBound99th, rows[j].UpperBound99th)
			overlapPercentage := overlap / math.Min(float64(canonical.UpperBound99th-canonical.LowerBound99th+1), float64(rows[j].UpperBound99th-rows[j].LowerBound99th+1))
			if overlapPercentage > RegressionRangeOverlapPrecThreshold {
				grouped[j] = true
				group = append(group, rows[j])
				seen[toTestVariantBranchKey(rows[j])] = true
			}
		}
		groups = append(groups, group)
	}
	return groups
}

func numberOfOverlapCommit(rl1, ru1, rl2, ru2 int64) float64 {
	return math.Min(float64(ru1), float64(ru2)) - math.Max(float64(rl1), float64(rl2)) + 1
}

// lessTestVariantBranchChangepoint returns whether element at i is smaller than element at j
// by comparing TestIDNum, VariantHash, RefHash, NonimalStartPosition.
func lessTestVariantBranchChangepoint(rows []*changepoints.ChangepointRow, i, j int) bool {
	switch {
	case rows[i].TestIDNum != rows[j].TestIDNum:
		return rows[i].TestIDNum < rows[j].TestIDNum
	case rows[i].VariantHash != rows[j].VariantHash:
		return rows[i].VariantHash < rows[j].VariantHash
	case rows[i].RefHash != rows[j].RefHash:
		return rows[i].RefHash < rows[j].RefHash
	default:
		return rows[i].NonimalStartPosition < rows[j].NonimalStartPosition
	}
}

// filterTestVariantBranchWithPredicate filters the changepoints inside each group. A group with no changepoint after the filter will be removed.
func filterTestVariantBranchWithPredicate(groups [][]*changepoints.ChangepointRow, predicate *pb.ChangepointPredicate) [][]*changepoints.ChangepointRow {
	if predicate == nil {
		return groups
	}
	fiteredGroups := [][]*changepoints.ChangepointRow{}
	for _, group := range groups {
		filtered := []*changepoints.ChangepointRow{}
		for _, g := range group {
			if !strings.HasPrefix(g.TestID, predicate.TestIdPrefix) {
				continue
			}
			rateChange := g.VerdictsFailureRateAfter - g.VerdictsFailureRateBefore
			if predicate.FailureRateChangeRange != nil &&
				(rateChange < float64(predicate.FailureRateChangeRange.LowerBound) ||
					rateChange > float64(predicate.FailureRateChangeRange.UpperBound)) {
				continue
			}
			filtered = append(filtered, g)
		}
		if len(filtered) > 0 {
			fiteredGroups = append(fiteredGroups, filtered)
		}
	}
	return fiteredGroups
}

func validateQueryChangepointGroupSummariesRequest(req *pb.QueryChangepointGroupSummariesRequest) error {
	if err := pbutil.ValidateProject(req.GetProject()); err != nil {
		return errors.Annotate(err, "project").Err()
	}
	if req.GetPredicate() != nil {
		if err := validateChangepointPredicate(req.GetPredicate()); err != nil {
			return errors.Annotate(err, "predicate").Err()
		}
	}
	return nil
}

func validateChangepointPredicate(predicate *pb.ChangepointPredicate) error {
	if predicate.GetTestIdPrefix() != "" {
		if err := validateTestIDPart(predicate.GetTestIdPrefix()); err != nil {
			return errors.Annotate(err, "test_id_prefix").Err()
		}
	}
	changeRange := predicate.FailureRateChangeRange
	if changeRange != nil {
		if changeRange.LowerBound < 0 || changeRange.LowerBound > 1 {
			return errors.Reason("failure_rate_change_range.lower_bound should between 0 and 1").Err()
		}
		if changeRange.UpperBound < 0 || changeRange.UpperBound > 1 {
			return errors.Reason("failure_rate_change_range.upper_bound should between 0 and 1").Err()
		}
		if changeRange.UpperBound <= changeRange.LowerBound {
			return errors.Reason("failure_rate_change_range.upper_bound must greater than failure_rate_change_range.lower_bound").Err()
		}
	}
	return nil
}
