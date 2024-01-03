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

package testresults

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/analysis/pbutil"
	pb "go.chromium.org/luci/analysis/proto/v1"
)

var testVariant1 = pbutil.Variant("key1", "val1", "key2", "val1")
var testVariant2 = pbutil.Variant("key1", "val2", "key2", "val1")
var testVariant3 = pbutil.Variant("key1", "val2", "key2", "val2")
var testVariant4 = pbutil.Variant("key1", "val1", "key2", "val2")

func createTestHistoryTestData(ctx context.Context, referenceTime time.Time) error {
	_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
		insertTVR := func(subRealm string, variant *pb.Variant) {
			span.BufferWrite(ctx, (&TestVariantRealm{
				Project:     "project",
				TestID:      "test_id",
				SubRealm:    subRealm,
				Variant:     variant,
				VariantHash: pbutil.VariantHash(variant),
			}).SaveUnverified())
		}

		insertTVR("realm", testVariant1)
		insertTVR("realm", testVariant2)
		insertTVR("realm", testVariant3)
		insertTVR("realm2", testVariant4)

		insertTV := func(partitionTime time.Time, variant *pb.Variant, invId string, status pb.TestVerdictStatus, hasUnsubmittedChanges bool, isFromBisection bool, avgDuration *time.Duration) {
			baseTestResult := NewTestResult().
				WithProject("project").
				WithTestID("test_id").
				WithVariantHash(pbutil.VariantHash(variant)).
				WithPartitionTime(partitionTime).
				WithIngestedInvocationID(invId).
				WithSubRealm("realm").
				WithStatus(pb.TestResultStatus_PASS).
				WithIsFromBisection(isFromBisection)
			if hasUnsubmittedChanges {
				sources := Sources{
					Changelists: []Changelist{
						{
							Host:      "anothergerrit.gerrit.instance",
							Change:    5471,
							Patchset:  6,
							OwnerKind: pb.ChangelistOwnerKind_HUMAN,
						},
						{
							Host:      "mygerrit-review.googlesource.com",
							Change:    4321,
							Patchset:  5,
							OwnerKind: pb.ChangelistOwnerKind_AUTOMATION,
						},
					},
				}
				baseTestResult = baseTestResult.WithSources(sources)
			} else {
				baseTestResult = baseTestResult.WithSources(Sources{})
			}

			trs := NewTestVerdict().
				WithBaseTestResult(baseTestResult.Build()).
				WithStatus(status).
				WithPassedAvgDuration(avgDuration).
				Build()
			for _, tr := range trs {
				span.BufferWrite(ctx, tr.SaveUnverified())
			}
		}

		day := 24 * time.Hour
		insertTV(referenceTime.Add(-1*time.Hour), testVariant1, "inv1", pb.TestVerdictStatus_EXPECTED, false, false, newDuration(22222*time.Microsecond))
		insertTV(referenceTime.Add(-12*time.Hour), testVariant1, "inv2", pb.TestVerdictStatus_EXONERATED, false, false, newDuration(1234567890123456*time.Microsecond))
		insertTV(referenceTime.Add(-24*time.Hour), testVariant2, "inv1", pb.TestVerdictStatus_FLAKY, false, false, nil)

		insertTV(referenceTime.Add(-day-1*time.Hour), testVariant1, "inv1", pb.TestVerdictStatus_UNEXPECTED, false, false, newDuration(33333*time.Microsecond))
		insertTV(referenceTime.Add(-day-12*time.Hour), testVariant1, "inv2", pb.TestVerdictStatus_UNEXPECTEDLY_SKIPPED, true, false, nil)
		insertTV(referenceTime.Add(-day-24*time.Hour), testVariant2, "inv1", pb.TestVerdictStatus_EXPECTED, true, false, nil)

		insertTV(referenceTime.Add(-2*day-3*time.Hour), testVariant3, "inv1", pb.TestVerdictStatus_EXONERATED, true, false, newDuration(88888*time.Microsecond))
		insertTV(referenceTime.Add(-1*time.Hour), testVariant4, "inv3", pb.TestVerdictStatus_EXPECTED, true, true, newDuration(22222*time.Microsecond))

		return nil
	})
	return err
}

func newDuration(value time.Duration) *time.Duration {
	d := new(time.Duration)
	*d = value
	return d
}

// June 17th, 2022 is a Friday. The preceding 5 * 24 weekday hour
// are as follows:
//
//	Inclusive              - Exclusive
//
// Interval 0: (-1 day) Thursday 8am  - (now)    Friday 8am
// Interval 1: (-2 day) Wednesday 8am - (-1 day) Thursday 8am
// Interval 2: (-3 day) Tuesday 8am   - (-2 day) Wednesday 8am
// Interval 3: (-4 day) Monday 8am    - (-3 day) Tuesday 8am
// Interval 4: (-7 day) Friday 8am    - (-4 day) Monday 8am
var referenceTime = time.Date(2022, time.June, 17, 8, 0, 0, 0, time.UTC)

// CreateQueryFailureRateTestData creates test data in Spanner for testing
// QueryFailureRate.
func CreateQueryFailureRateTestData(ctx context.Context) error {
	var1 := pbutil.Variant("key1", "val1", "key2", "val1")
	var2 := pbutil.Variant("key1", "val2", "key2", "val1")
	var3 := pbutil.Variant("key1", "val2", "key2", "val2")

	_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
		insertTV := func(partitionTime time.Time, variant *pb.Variant, invId string, runStatuses []RunStatus, clOwnerKind pb.ChangelistOwnerKind, changeListNumber ...int64) {
			baseTestResult := NewTestResult().
				WithProject("project").
				WithTestID("test_id").
				WithVariantHash(pbutil.VariantHash(variant)).
				WithPartitionTime(partitionTime).
				WithIngestedInvocationID(invId).
				WithSubRealm("realm").
				WithStatus(pb.TestResultStatus_PASS)

			var changelists []Changelist
			for _, clNum := range changeListNumber {
				changelists = append(changelists, Changelist{
					Host:      "mygerrit-review.googlesource.com",
					Change:    clNum,
					Patchset:  5,
					OwnerKind: clOwnerKind,
				})
			}
			sources := Sources{
				Changelists: changelists,
			}
			baseTestResult = baseTestResult.WithSources(sources)

			trs := NewTestVerdict().
				WithBaseTestResult(baseTestResult.Build()).
				WithRunStatus(runStatuses...).
				Build()
			for _, tr := range trs {
				span.BufferWrite(ctx, tr.SaveUnverified())
			}
		}

		// pass, fail is shorthand here for expected and unexpected run,
		// where for the purposes of this RPC, a flaky run counts as
		// "expected" (as it has at least one expected result).
		passFail := []RunStatus{Flaky, Unexpected}
		failPass := []RunStatus{Unexpected, Flaky}
		pass := []RunStatus{Flaky}
		fail := []RunStatus{Unexpected}
		failFail := []RunStatus{Unexpected, Unexpected}

		day := 24 * time.Hour

		automationOwner := pb.ChangelistOwnerKind_AUTOMATION
		humanOwner := pb.ChangelistOwnerKind_HUMAN
		unspecifiedOwner := pb.ChangelistOwnerKind_CHANGELIST_OWNER_UNSPECIFIED

		insertTV(referenceTime.Add(-6*day), var1, "inv1", failPass, unspecifiedOwner)
		// duplicate-cl result should not be used, inv3 result should be
		// used instead (as only one verdict per changelist is used, and
		// inv3 is more recent).
		insertTV(referenceTime.Add(-4*day), var1, "duplicate-cl", failPass, humanOwner, 1)
		// duplicate-cl2 result should not be used, inv3 result should be used instead
		// (as only one verdict per changelist is used, and inv3 is flaky
		// and this is not).
		insertTV(referenceTime.Add(-1*time.Hour), var1, "duplicate-cl2", pass, humanOwner, 1)

		insertTV(referenceTime.Add(-4*day), var1, "inv2", pass, unspecifiedOwner, 2)
		insertTV(referenceTime.Add(-2*time.Hour), var1, "inv3", failPass, humanOwner, 1)

		// inv4 should not be used as the CL tested is authored by automation.
		insertTV(referenceTime.Add(-3*day), var1, "inv4", failPass, automationOwner, 11)
		insertTV(referenceTime.Add(-3*day), var1, "inv5", passFail, unspecifiedOwner, 3)
		insertTV(referenceTime.Add(-2*day), var1, "inv6", fail, humanOwner, 4)
		insertTV(referenceTime.Add(-3*day), var1, "inv7", failFail, unspecifiedOwner)
		// should not be used, as tests multiple CLs, and too hard
		// to deduplicate the verdicts.
		insertTV(referenceTime.Add(-2*day), var1, "many-cl", failPass, humanOwner, 1, 3)

		// should not be used, as times  fall outside the queried intervals.
		insertTV(referenceTime.Add(-7*day-time.Microsecond), var1, "too-early", failPass, humanOwner, 5)
		insertTV(referenceTime, var1, "too-late", failPass, humanOwner, 6)

		insertTV(referenceTime.Add(-4*day), var2, "inv1", failPass, humanOwner, 1)
		insertTV(referenceTime.Add(-3*day), var2, "inv2", failPass, humanOwner, 2)

		insertTV(referenceTime.Add(-5*day), var3, "duplicate-cl1", passFail, humanOwner, 1)
		insertTV(referenceTime.Add(-3*day), var3, "duplicate-cl2", failPass, humanOwner, 1)
		insertTV(referenceTime.Add(-1*day), var3, "inv8", failPass, humanOwner, 1)

		return nil
	})
	return err
}

func QueryFailureRateSampleRequest() (project string, asAtTime time.Time, testVariants []*pb.TestVariantIdentifier) {
	var1 := pbutil.Variant("key1", "val1", "key2", "val1")
	var3 := pbutil.Variant("key1", "val2", "key2", "val2")
	testVariants = []*pb.TestVariantIdentifier{
		{
			TestId:  "test_id",
			Variant: var1,
		},
		{
			TestId:  "test_id",
			Variant: var3,
		},
	}
	asAtTime = time.Date(2022, time.June, 17, 8, 0, 0, 0, time.UTC)
	return "project", asAtTime, testVariants
}

// QueryFailureRateSampleResponse returns expected response data from QueryFailureRate
// after being invoked with QueryFailureRateSampleRequest.
// It is assumed test data was setup with CreateQueryFailureRateTestData.
func QueryFailureRateSampleResponse() *pb.QueryTestVariantFailureRateResponse {
	var1 := pbutil.Variant("key1", "val1", "key2", "val1")
	var3 := pbutil.Variant("key1", "val2", "key2", "val2")

	day := 24 * time.Hour

	intervals := []*pb.QueryTestVariantFailureRateResponse_Interval{
		{
			IntervalAge: 1,
			StartTime:   timestamppb.New(referenceTime.Add(-1 * day)),
			EndTime:     timestamppb.New(referenceTime),
		},
		{
			IntervalAge: 2,
			StartTime:   timestamppb.New(referenceTime.Add(-2 * day)),
			EndTime:     timestamppb.New(referenceTime.Add(-1 * day)),
		},
		{
			IntervalAge: 3,
			StartTime:   timestamppb.New(referenceTime.Add(-3 * day)),
			EndTime:     timestamppb.New(referenceTime.Add(-2 * day)),
		},
		{
			IntervalAge: 4,
			StartTime:   timestamppb.New(referenceTime.Add(-4 * day)),
			EndTime:     timestamppb.New(referenceTime.Add(-3 * day)),
		},
		{
			IntervalAge: 5,
			StartTime:   timestamppb.New(referenceTime.Add(-7 * day)),
			EndTime:     timestamppb.New(referenceTime.Add(-4 * day)),
		},
	}

	analysis := []*pb.TestVariantFailureRateAnalysis{
		{
			TestId:  "test_id",
			Variant: var1,
			IntervalStats: []*pb.TestVariantFailureRateAnalysis_IntervalStats{
				{
					IntervalAge:           1,
					TotalRunFlakyVerdicts: 1, // inv3.
				},
				{
					IntervalAge:                2,
					TotalRunUnexpectedVerdicts: 1, // inv6.
				},
				{
					IntervalAge:                3,
					TotalRunFlakyVerdicts:      1, // inv5.
					TotalRunUnexpectedVerdicts: 1, // inv7.
				},
				{
					IntervalAge:              4,
					TotalRunExpectedVerdicts: 1, // inv2.
				},
				{
					IntervalAge:           5,
					TotalRunFlakyVerdicts: 1, //inv1.

				},
			},
			RunFlakyVerdictExamples: []*pb.TestVariantFailureRateAnalysis_VerdictExample{
				{
					PartitionTime:        timestamppb.New(referenceTime.Add(-2 * time.Hour)),
					IngestedInvocationId: "inv3",
					Changelists:          expectedPBChangelist(1, pb.ChangelistOwnerKind_HUMAN),
				},
				{
					PartitionTime:        timestamppb.New(referenceTime.Add(-3 * day)),
					IngestedInvocationId: "inv5",
					Changelists:          expectedPBChangelist(3, pb.ChangelistOwnerKind_CHANGELIST_OWNER_UNSPECIFIED),
				},
				{
					PartitionTime:        timestamppb.New(referenceTime.Add(-6 * day)),
					IngestedInvocationId: "inv1",
				},
			},
			// inv4 should not be included as it is a CL authored by automation.
			RecentVerdicts: []*pb.TestVariantFailureRateAnalysis_RecentVerdict{
				{
					PartitionTime:        timestamppb.New(referenceTime.Add(-2 * time.Hour)),
					IngestedInvocationId: "inv3",
					Changelists:          expectedPBChangelist(1, pb.ChangelistOwnerKind_HUMAN),
					HasUnexpectedRuns:    true,
				},
				{
					PartitionTime:        timestamppb.New(referenceTime.Add(-2 * day)),
					IngestedInvocationId: "inv6",
					Changelists:          expectedPBChangelist(4, pb.ChangelistOwnerKind_HUMAN),
					HasUnexpectedRuns:    true,
				},
				{
					PartitionTime:        timestamppb.New(referenceTime.Add(-3 * day)),
					IngestedInvocationId: "inv5",
					Changelists:          expectedPBChangelist(3, pb.ChangelistOwnerKind_CHANGELIST_OWNER_UNSPECIFIED),
					HasUnexpectedRuns:    true,
				},
				{
					PartitionTime:        timestamppb.New(referenceTime.Add(-3 * day)),
					IngestedInvocationId: "inv7",
					HasUnexpectedRuns:    true,
				},
				{
					PartitionTime:        timestamppb.New(referenceTime.Add(-4 * day)),
					IngestedInvocationId: "inv2",
					Changelists:          expectedPBChangelist(2, pb.ChangelistOwnerKind_CHANGELIST_OWNER_UNSPECIFIED),
					HasUnexpectedRuns:    false,
				},
				{
					PartitionTime:        timestamppb.New(referenceTime.Add(-6 * day)),
					IngestedInvocationId: "inv1",
					HasUnexpectedRuns:    true,
				},
			},
		},
		{
			TestId:  "test_id",
			Variant: var3,
			IntervalStats: []*pb.TestVariantFailureRateAnalysis_IntervalStats{
				{
					IntervalAge:           1,
					TotalRunFlakyVerdicts: 1, // inv8.
				},
				{
					IntervalAge: 2,
				},
				{
					IntervalAge: 3,
				},
				{
					IntervalAge: 4,
				},
				{
					IntervalAge: 5,
				},
			},
			RunFlakyVerdictExamples: []*pb.TestVariantFailureRateAnalysis_VerdictExample{
				{
					PartitionTime:        timestamppb.New(referenceTime.Add(-1 * day)),
					IngestedInvocationId: "inv8",
					Changelists:          expectedPBChangelist(1, pb.ChangelistOwnerKind_HUMAN),
				},
			},
			RecentVerdicts: []*pb.TestVariantFailureRateAnalysis_RecentVerdict{
				{
					PartitionTime:        timestamppb.New(referenceTime.Add(-1 * day)),
					IngestedInvocationId: "inv8",
					Changelists:          expectedPBChangelist(1, pb.ChangelistOwnerKind_HUMAN),
					HasUnexpectedRuns:    true,
				},
			},
		},
	}

	return &pb.QueryTestVariantFailureRateResponse{
		Intervals:    intervals,
		TestVariants: analysis,
	}
}

func expectedPBChangelist(change int64, ownerKind pb.ChangelistOwnerKind) []*pb.Changelist {
	return []*pb.Changelist{
		{
			Host:      "mygerrit-review.googlesource.com",
			Change:    change,
			Patchset:  5,
			OwnerKind: ownerKind,
		},
	}
}

// CreateQueryStabilityTestData creates test data in Spanner for testing
// QueryStability.
func CreateQueryStabilityTestData(ctx context.Context) error {
	var1 := pbutil.Variant("key1", "val1", "key2", "val1")
	var2 := pbutil.Variant("key1", "val2", "key2", "val1")
	var3 := pbutil.Variant("key1", "val2", "key2", "val2")

	onBranch := pbutil.SourceRefHash(&pb.SourceRef{
		System: &pb.SourceRef_Gitiles{
			Gitiles: &pb.GitilesRef{
				Host:    "mysources.googlesource.com",
				Project: "myproject/src",
				Ref:     "refs/heads/mybranch",
			},
		},
	})
	otherBranch := pbutil.SourceRefHash(&pb.SourceRef{
		System: &pb.SourceRef_Gitiles{
			Gitiles: &pb.GitilesRef{
				Host:    "mysources.googlesource.com",
				Project: "myproject/src",
				Ref:     "refs/heads/otherbranch",
			},
		},
	})

	type verdict struct {
		partitionTime time.Time
		variant       *pb.Variant
		invocationID  string
		runStatuses   []RunStatus
		sources       Sources
	}

	changelists := func(clOwnerKind pb.ChangelistOwnerKind, numbers ...int64) []Changelist {
		var changelists []Changelist
		for _, clNum := range numbers {
			changelists = append(changelists, Changelist{
				Host:      "mygerrit-review.googlesource.com",
				Change:    clNum,
				Patchset:  5,
				OwnerKind: clOwnerKind,
			})
		}
		return changelists
	}

	_, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
		// pass, fail is shorthand here for expected and unexpected run,
		// where for the purposes of this RPC, a flaky run counts as
		// "expected" (as it has at least one expected result).
		failPass := []RunStatus{Unexpected, Flaky}
		pass := []RunStatus{Flaky}
		fail := []RunStatus{Unexpected}
		failFail := []RunStatus{Unexpected, Unexpected}

		day := 24 * time.Hour

		automationOwner := pb.ChangelistOwnerKind_AUTOMATION
		humanOwner := pb.ChangelistOwnerKind_HUMAN
		unspecifiedOwner := pb.ChangelistOwnerKind_CHANGELIST_OWNER_UNSPECIFIED

		verdicts := []verdict{
			{
				partitionTime: referenceTime.Add(-14*day - time.Microsecond),
				variant:       var1,
				// Partition time too early, so should be ignored.
				invocationID: "sourceverdict0-ignore-partitiontime",
				runStatuses:  failPass,
				sources: Sources{
					RefHash:  onBranch,
					Position: 1,
				},
			},
			{
				partitionTime: referenceTime.Add(-13*day - 1*time.Hour),
				variant:       var1,
				invocationID:  "sourceverdict1",
				runStatuses:   failPass,
				sources: Sources{
					RefHash:  onBranch,
					Position: 90,
				},
			},
			{
				partitionTime: referenceTime.Add(-12 * day),
				variant:       var1,
				invocationID:  "sourceverdict2",
				runStatuses:   failPass,
				sources: Sources{
					RefHash:  onBranch,
					Position: 100,
				},
			},
			{
				partitionTime: referenceTime.Add(-10 * day),
				variant:       var1,
				invocationID:  "sourceverdict3-part1",
				runStatuses:   fail,
				sources: Sources{
					RefHash:     onBranch,
					Position:    100,
					Changelists: changelists(humanOwner, 1),
				},
			},
			{
				partitionTime: referenceTime.Add(-9 * day),
				variant:       var1,
				// Should combine with sourceverdict3-part1 to produce a run-flaky verdict, as it
				// has the same sources under test.
				invocationID: "sourceverdict3-part2",
				runStatuses:  pass,
				sources: Sources{
					RefHash:     onBranch,
					Position:    100,
					Changelists: changelists(humanOwner, 1),
				},
			},
			{
				partitionTime: referenceTime.Add(-8*day - 3*time.Hour),
				variant:       var1,
				// source verdict 3 should be used preferentially as it is flaky
				// and tests the same CL.
				invocationID: "sourceverdict4-ignore",
				runStatuses:  pass,
				sources: Sources{
					RefHash:     onBranch,
					Position:    120,
					Changelists: changelists(humanOwner, 1),
				},
			},
			{
				partitionTime: referenceTime.Add(-8*day - 2*time.Hour),
				variant:       var1,
				invocationID:  "sourceverdict5",
				runStatuses:   pass,
				sources: Sources{
					RefHash:     onBranch,
					Position:    120,
					Changelists: changelists(unspecifiedOwner, 2),
				},
			},
			{
				partitionTime: referenceTime.Add(-8*day - time.Hour),
				variant:       var1,
				invocationID:  "sourceverdict6",
				runStatuses:   failPass,
				sources: Sources{
					RefHash:  onBranch,
					Position: 120,
					IsDirty:  true,
				},
			},
			{
				partitionTime: referenceTime.Add(-8 * day),
				variant:       var1,
				// Should be distinct from source verdict 5 because both have
				// IsDirty set, so we cannot confirm the soruces are identical.
				invocationID: "sourceverdict7",
				runStatuses:  failPass,
				sources: Sources{
					RefHash:  onBranch,
					Position: 120,
					IsDirty:  true,
				},
			},
			{
				partitionTime: referenceTime.Add(-8 * day),
				variant:       var1,
				// Automation-authored, so should be ignored.
				invocationID: "sourceverdict8-ignore",
				runStatuses:  failPass,
				sources: Sources{
					RefHash:     onBranch,
					Position:    120,
					Changelists: changelists(automationOwner, 4),
				},
			},
			{
				partitionTime: referenceTime.Add(-7 * day),
				variant:       var1,
				invocationID:  "sourceverdict9-part1",
				runStatuses:   failFail,
				sources: Sources{
					RefHash:  onBranch,
					Position: 128,
				},
			},
			{
				partitionTime: referenceTime.Add(-7 * day),
				variant:       var1,
				// Should merge with sourceverdict8-part1 due to sharing
				// same sources.
				invocationID: "sourceverdict9-part2",
				runStatuses:  pass,
				sources: Sources{
					RefHash:  onBranch,
					Position: 128,
				},
			},
			{
				partitionTime: referenceTime.Add(-7 * day),
				variant:       var2,
				// Different variant, so should be ignored.
				invocationID: "sourceverdict10-ignore-var2",
				runStatuses:  failPass,
				sources: Sources{
					RefHash:  onBranch,
					Position: 130,
				},
			},
			{
				partitionTime: referenceTime.Add(-7 * day),
				variant:       var3,
				// For variant 3.
				invocationID: "sourceverdict11",
				runStatuses:  failPass,
				sources: Sources{
					RefHash:  otherBranch,
					Position: 130,
				},
			},
			{
				partitionTime: referenceTime.Add(-7 * day),
				variant:       var1,
				// Other branch, so should be ignored.
				invocationID: "sourceverdict12-ignore-offbranch",
				runStatuses:  failPass,
				sources: Sources{
					RefHash:  otherBranch,
					Position: 130,
				},
			},
			{
				partitionTime: referenceTime.Add(-7 * day),
				variant:       var1,
				invocationID:  "sourceverdict13-ignore-no-sources",
				runStatuses:   pass,
				sources: Sources{
					Changelists: changelists(pb.ChangelistOwnerKind_HUMAN, 10),
				},
			},
			{
				partitionTime: referenceTime.Add(-6 * day),
				variant:       var1,
				invocationID:  "sourceverdict14",
				runStatuses:   pass,
				sources: Sources{
					RefHash:  onBranch,
					Position: 129,
				},
			},
			// Begin consecutive failure streak.
			{
				partitionTime: referenceTime.Add(-6 * day),
				variant:       var1,
				invocationID:  "sourceverdict15-part1",
				runStatuses:   failFail,
				sources: Sources{
					RefHash:  onBranch,
					Position: 130,
				},
			},
			{
				partitionTime: referenceTime.Add(-6 * day),
				variant:       var1,
				// Should merge with sourceverdict13-part1 due to sharing
				// same sources.
				invocationID: "sourceverdict15-part2",
				runStatuses:  failFail,
				sources: Sources{
					RefHash:  onBranch,
					Position: 130,
				},
			},
			{
				partitionTime: referenceTime.Add(-1 * day),
				variant:       var1,
				invocationID:  "sourceverdict16",
				runStatuses:   failFail,
				sources: Sources{
					RefHash:  onBranch,
					Position: 140,
				},
			},
		}

		for _, v := range verdicts {
			baseTestResult := NewTestResult().
				WithProject("project").
				WithTestID("test_id").
				WithVariantHash(pbutil.VariantHash(v.variant)).
				WithPartitionTime(v.partitionTime).
				WithIngestedInvocationID(v.invocationID).
				WithSubRealm("realm").
				WithStatus(pb.TestResultStatus_PASS).
				WithSources(v.sources)

			trs := NewTestVerdict().
				WithBaseTestResult(baseTestResult.Build()).
				WithRunStatus(v.runStatuses...).
				Build()
			for _, tr := range trs {
				span.BufferWrite(ctx, tr.SaveUnverified())
			}
		}

		return nil
	})
	return err
}

func QueryStabilitySampleRequest() QueryStabilityOptions {
	var1 := pbutil.Variant("key1", "val1", "key2", "val1")
	var3 := pbutil.Variant("key1", "val2", "key2", "val2")
	testVariants := []*pb.QueryTestVariantStabilityRequest_TestVariantPosition{
		{
			TestId:  "test_id",
			Variant: var1,
			Sources: &pb.Sources{
				GitilesCommit: &pb.GitilesCommit{
					Host:       "mysources.googlesource.com",
					Project:    "myproject/src",
					Ref:        "refs/heads/mybranch",
					CommitHash: "aabbccddeeff00112233aabbccddeeff00112233",
					Position:   130,
				},
			},
		},
		{
			TestId:  "test_id",
			Variant: var3,
			Sources: &pb.Sources{
				GitilesCommit: &pb.GitilesCommit{
					Host:       "mysources.googlesource.com",
					Project:    "myproject/src",
					Ref:        "refs/heads/otherbranch",
					CommitHash: "00bbccddeeff00112233aabbccddeeff00112233",
					Position:   120,
				},
			},
		},
	}
	return QueryStabilityOptions{
		Project:      "project",
		SubRealms:    []string{"realm"},
		TestVariants: testVariants,
		Criteria:     CreateSampleStabilityCriteria(),
		AsAtTime:     time.Date(2022, time.June, 17, 8, 0, 0, 0, time.UTC),
	}
}

func CreateSampleStabilityCriteria() *pb.TestStabilityCriteria {
	return &pb.TestStabilityCriteria{
		FailureRate: &pb.TestStabilityCriteria_FailureRateCriteria{
			FailureThreshold:            7,
			ConsecutiveFailureThreshold: 3,
		},
		FlakeRate: &pb.TestStabilityCriteria_FlakeRateCriteria{
			// Use 5 instead of a more typical value like 100 because of the
			// limited sample data.
			MinWindow:          5,
			FlakeThreshold:     2,
			FlakeRateThreshold: 0.01,
		},
	}
}

// QueryStabilitySampleResponse returns expected response data from QueryFailureRate
// after being invoked with QueryFailureRateSampleRequest.
// It is assumed test data was setup with CreateQueryFailureRateTestData.
func QueryStabilitySampleResponse() *pb.QueryTestVariantStabilityResponse {
	var1 := pbutil.Variant("key1", "val1", "key2", "val1")
	var3 := pbutil.Variant("key1", "val2", "key2", "val2")

	analysis := []*pb.TestVariantStabilityAnalysis{
		{
			TestId:  "test_id",
			Variant: var1,
			FailureRate: &pb.TestVariantStabilityAnalysis_FailureRate{
				IsMet:                         true,
				UnexpectedTestRuns:            8,
				ConsecutiveUnexpectedTestRuns: 6,
				RecentVerdicts: []*pb.TestVariantStabilityAnalysis_FailureRate_RecentVerdict{
					{
						Position:       140,
						Invocations:    []string{"sourceverdict16"},
						UnexpectedRuns: 2,
						TotalRuns:      2,
					},
					{
						Position:       130,
						Invocations:    []string{"sourceverdict15-part1", "sourceverdict15-part2"},
						UnexpectedRuns: 4,
						TotalRuns:      4,
					},
					{
						Position:    129,
						Invocations: []string{"sourceverdict14"},
						TotalRuns:   1,
					},
					{
						Position:       128,
						Invocations:    []string{"sourceverdict9-part1", "sourceverdict9-part2"},
						TotalRuns:      3,
						UnexpectedRuns: 2,
					},
					{
						Position:       120,
						Invocations:    []string{"sourceverdict7"},
						UnexpectedRuns: 1,
						TotalRuns:      2,
					},
				},
			},
			FlakeRate: &pb.TestVariantStabilityAnalysis_FlakeRate{
				IsMet:            true,
				TotalVerdicts:    9,
				RunFlakyVerdicts: 5,
				FlakeExamples: []*pb.TestVariantStabilityAnalysis_FlakeRate_VerdictExample{
					{
						Position:    128,
						Invocations: []string{"sourceverdict9-part1", "sourceverdict9-part2"},
					},
					{
						Position:    120,
						Invocations: []string{"sourceverdict7"},
					},
					{
						Position:    120,
						Invocations: []string{"sourceverdict6"},
					},
					{
						Position:    100,
						Invocations: []string{"sourceverdict3-part1", "sourceverdict3-part2"},
						Changelists: []*pb.Changelist{
							{
								Host:      "mygerrit-review.googlesource.com",
								Change:    1,
								Patchset:  5,
								OwnerKind: pb.ChangelistOwnerKind_HUMAN,
							},
						},
					},
					{
						Position:    100,
						Invocations: []string{"sourceverdict2"},
					},
				},
				StartPosition: 100,
				EndPosition:   140,
			},
		},
		{
			TestId:  "test_id",
			Variant: var3,
			FailureRate: &pb.TestVariantStabilityAnalysis_FailureRate{
				IsMet:                         false,
				UnexpectedTestRuns:            1,
				ConsecutiveUnexpectedTestRuns: 1,
				RecentVerdicts: []*pb.TestVariantStabilityAnalysis_FailureRate_RecentVerdict{
					{
						Position:       130,
						Invocations:    []string{"sourceverdict11"},
						UnexpectedRuns: 1,
						TotalRuns:      2,
					},
				},
			},
			FlakeRate: &pb.TestVariantStabilityAnalysis_FlakeRate{
				IsMet:            false,
				RunFlakyVerdicts: 1,
				TotalVerdicts:    1,
				FlakeExamples: []*pb.TestVariantStabilityAnalysis_FlakeRate_VerdictExample{
					{
						Position:    130,
						Invocations: []string{"sourceverdict11"},
					},
				},
				StartPosition: 130,
				EndPosition:   130,
			},
		},
	}

	return &pb.QueryTestVariantStabilityResponse{
		TestVariants: analysis,
		Criteria:     CreateSampleStabilityCriteria(),
	}
}

// QueryStabilitySampleResponseLargeWindow is the expected response from
// QueryStability for FlakeRate.MinWindow = 100.
func QueryStabilitySampleResponseLargeWindow() *pb.QueryTestVariantStabilityResponse {
	rsp := QueryStabilitySampleResponse()
	fr := rsp.TestVariants[0].FlakeRate
	fr.TotalVerdicts++
	fr.RunFlakyVerdicts++

	// Include verdicts outside the normal window, but within the last 14 days.
	fr.FlakeExamples = append(fr.FlakeExamples, &pb.TestVariantStabilityAnalysis_FlakeRate_VerdictExample{
		Position:    90,
		Invocations: []string{"sourceverdict1"},
	})
	fr.StartPosition = 90

	rsp.Criteria.FlakeRate.MinWindow = 100
	return rsp
}
