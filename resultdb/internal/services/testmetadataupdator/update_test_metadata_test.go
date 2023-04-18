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

package testmetadataupdator

import (
	"context"
	"strconv"
	"testing"
	"time"

	"cloud.google.com/go/spanner"
	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/internal/testmetadata"
	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/internal/testutil/insert"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

func TestFieldExistenceBitField(t *testing.T) {
	Convey(`FieldExistenceBitField`, t, func() {
		Convey("full test metadata", func() {
			md := fakeFullTestMetadata("testname")

			res := fieldExistenceBitField(md)
			expected, err := strconv.ParseInt("11111", 2, 64)
			So(err, ShouldBeNil)
			So(res, ShouldEqual, uint8(expected))
		})

		Convey("partial test metadata", func() {
			md := &pb.TestMetadata{
				Location:     &pb.TestLocation{FileName: "testfilename"},
				BugComponent: &pb.BugComponent{},
			}

			res := fieldExistenceBitField(md)
			expected, err := strconv.ParseInt("10100", 2, 64)
			So(err, ShouldBeNil)
			So(res, ShouldEqual, uint8(expected))
		})

		Convey("empty test metadata", func() {
			md := &pb.TestMetadata{}

			res := fieldExistenceBitField(md)
			expected, err := strconv.ParseInt("0", 2, 64)
			So(err, ShouldBeNil)
			So(res, ShouldEqual, uint8(expected))
		})
	})
}

func TestFindDescendants(t *testing.T) {

	Convey(`FindDescendants`, t, func() {
		ctx := testutil.SpannerTestContext(t)
		sources := spanutil.Compressed(pbutil.MustMarshal(&pb.Sources{
			GitilesCommit: &pb.GitilesCommit{Host: "testHost"},
			IsDirty:       false,
		}))
		Convey(`Includes inherited and non-inherted: a->b, a->c`, func() {
			testutil.MustApply(ctx, testutil.CombineMutations(
				insert.InvocationWithInclusions("a", pb.Invocation_FINALIZING, map[string]any{"Sources": sources}, "b", "c"),
				insert.InvocationWithInclusions("b", pb.Invocation_ACTIVE, map[string]any{"InheritSources": true}),
				insert.InvocationWithInclusions("c", pb.Invocation_FINALIZING, map[string]any{"Sources": sources}),
			)...)

			invs, err := findDescendants(ctx, "a")
			So(err, ShouldBeNil)
			So(invs, ShouldResemble, invocations.NewIDSet("a", "b"))
		})

		Convey(`Includes indirectly inherited a->b->c`, func() {
			testutil.MustApply(ctx, testutil.CombineMutations(
				insert.InvocationWithInclusions("a", pb.Invocation_FINALIZING, map[string]any{"Sources": sources}, "b"),
				insert.InvocationWithInclusions("b", pb.Invocation_ACTIVE, map[string]any{"InheritSources": true}, "c"),
				insert.InvocationWithInclusions("c", pb.Invocation_FINALIZING, map[string]any{"InheritSources": true}),
			)...)

			invs, err := findDescendants(ctx, "a")
			So(err, ShouldBeNil)
			So(invs, ShouldResemble, invocations.NewIDSet("a", "b", "c"))
		})

		Convey(`Cycle with one node: a->b<->b`, func() {
			testutil.MustApply(ctx, testutil.CombineMutations(
				insert.InvocationWithInclusions("a", pb.Invocation_FINALIZING, map[string]any{"Sources": sources}, "b"),
				insert.InvocationWithInclusions("b", pb.Invocation_ACTIVE, map[string]any{"InheritSources": true}, "b"),
			)...)

			invs, err := findDescendants(ctx, "a")
			So(err, ShouldBeNil)
			So(invs, ShouldResemble, invocations.NewIDSet("a", "b"))
		})

		Convey(`Cycle with two: a->b<->c`, func() {
			testutil.MustApply(ctx, testutil.CombineMutations(
				insert.InvocationWithInclusions("a", pb.Invocation_FINALIZING, map[string]any{"Sources": sources}, "b"),
				insert.InvocationWithInclusions("b", pb.Invocation_ACTIVE, map[string]any{"InheritSources": true}, "c"),
				insert.InvocationWithInclusions("c", pb.Invocation_FINALIZING, map[string]any{"InheritSources": true}, "b"),
			)...)

			invs, err := findDescendants(ctx, "a")
			So(err, ShouldBeNil)
			So(invs, ShouldResemble, invocations.NewIDSet("a", "b", "c"))
		})
	})
}

func TestUpdateTestMetadata(t *testing.T) {

	Convey(`Error`, t, func() {
		ctx := testutil.SpannerTestContext(t)
		testInvocationID := invocations.ID("inv1")

		Convey(`Invocation not finalized`, func() {
			testutil.MustApply(ctx, insert.Invocation(testInvocationID, pb.Invocation_FINALIZING, nil))

			err := updateTestMetadata(ctx, testInvocationID)
			So(err, ShouldErrLike, "Invocation is not finalized")
		})
	})

	Convey(`Skip invocation`, t, func() {
		ctx := testutil.SpannerTestContext(t)
		testInvocationID := invocations.ID("inv1")

		Convey(`Invocation have sources inherited`, func() {
			testutil.MustApply(ctx, insert.Invocation(testInvocationID, pb.Invocation_FINALIZED, map[string]any{
				"InheritSources": true,
			}))

			err := updateTestMetadata(ctx, testInvocationID)
			So(err, ShouldBeNil)
		})
	})

	Convey(`No error`, t, func() {
		ctx := testutil.SpannerTestContext(t)

		verifyTestMetadata := func(ctx context.Context, key spanner.Key, expected *testmetadata.TestMetadataRow) {
			// Read from spanner.
			row := &testmetadata.TestMetadataRow{}
			var compressedTestMetadata spanutil.Compressed
			var compressedSourceRef spanutil.Compressed
			var position int64
			testutil.MustReadRow(ctx, "TestMetadata", key, map[string]any{
				"Project":      &row.Project,
				"TestId":       &row.TestID,
				"RefHash":      &row.RefHash,
				"SubRealm":     &row.SubRealm,
				"TestMetadata": &compressedTestMetadata,
				"SourceRef":    &compressedSourceRef,
				"Position":     &position,
			})
			row.TestMetadata = &pb.TestMetadata{}
			err := proto.Unmarshal(compressedTestMetadata, row.TestMetadata)
			So(err, ShouldBeNil)
			row.SourceRef = &pb.SourceRef{}
			err = proto.Unmarshal(compressedSourceRef, row.SourceRef)
			So(err, ShouldBeNil)
			row.Position = uint64(position)
			// Validate.
			// ShouldResemble does not work on struct with nested proto buffer.
			// So we compare each proto field separately.
			So(row.TestMetadata, ShouldResembleProto, expected.TestMetadata)
			So(row.SourceRef, ShouldResembleProto, expected.SourceRef)
			row.TestMetadata = nil
			row.SourceRef = nil
			expected.TestMetadata = nil
			expected.SourceRef = nil
			So(row, ShouldResemble, expected)
		}
		Convey(`Save test metadata for new test`, func() {
			testInvocationID := invocations.ID("inv1")
			sources, sourceRef, refHash := fakeSources(2)
			testutil.MustApply(ctx,
				insert.Invocation(testInvocationID, pb.Invocation_FINALIZED, map[string]any{
					"Realm":   "testproject:testrealm",
					"Sources": spanutil.Compressed(pbutil.MustMarshal(sources))}))
			testutil.MustApply(ctx, insert.TestResultMessages([]*pb.TestResult{
				{
					Name:         pbutil.TestResultName(string(testInvocationID), "testID", "1"),
					TestMetadata: &pb.TestMetadata{Name: "othertestname"},
				},
				{
					Name:         pbutil.TestResultName(string(testInvocationID), "testID", "0"),
					TestMetadata: fakeFullTestMetadata("testname"),
				}})...)

			err := updateTestMetadata(ctx, testInvocationID)
			So(err, ShouldBeNil)
			expected := &testmetadata.TestMetadataRow{
				Project:      "testproject",
				TestID:       "testID",
				RefHash:      refHash,
				SubRealm:     "testrealm",
				SourceRef:    sourceRef,
				TestMetadata: fakeFullTestMetadata("testname"), // From test result.
				Position:     2,                                // From Invocation sources.
			}
			verifyTestMetadata(ctx, spanner.Key{"testproject", "testID", refHash, "testrealm"}, expected)
		})

		Convey(`Save test metadata for new tests from different invocations`, func() {
			testInvocationID := invocations.ID("inv1")
			includedInvocationID := invocations.ID("includedinv")
			sources, sourceRef, refHash := fakeSources(2)
			testutil.MustApply(ctx,
				testutil.CombineMutations(
					insert.InvocationWithInclusions(testInvocationID, pb.Invocation_FINALIZED, map[string]any{
						"Realm":   "testproject:testrealm",
						"Sources": spanutil.Compressed(pbutil.MustMarshal(sources))}, includedInvocationID),
					insert.InvocationWithInclusions(includedInvocationID, pb.Invocation_FINALIZED, map[string]any{
						"Realm":          "testproject:otherRealm",
						"InheritSources": true}),
				)...)
			testutil.MustApply(ctx, insert.TestResultMessages([]*pb.TestResult{
				{
					Name:         pbutil.TestResultName(string(testInvocationID), "testID", "1"),
					TestMetadata: &pb.TestMetadata{Name: "testname"},
				},
				{
					Name:         pbutil.TestResultName(string(includedInvocationID), "includedTestID", "1"),
					TestMetadata: &pb.TestMetadata{Name: "includedtestname"},
				}})...)

			err := updateTestMetadata(ctx, testInvocationID)
			So(err, ShouldBeNil)
			verifyTestMetadata(ctx, spanner.Key{"testproject", "testID", refHash, "testrealm"}, &testmetadata.TestMetadataRow{
				Project:      "testproject",
				TestID:       "testID",
				RefHash:      refHash,
				SubRealm:     "testrealm",
				SourceRef:    sourceRef,
				TestMetadata: &pb.TestMetadata{Name: "testname"}, // From test result.
				Position:     2,                                  // From Invocation sources.
			})
			verifyTestMetadata(ctx, spanner.Key{"testproject", "includedTestID", refHash, "otherRealm"}, &testmetadata.TestMetadataRow{
				Project:      "testproject",
				TestID:       "includedTestID",
				RefHash:      refHash,
				SubRealm:     "otherRealm",
				SourceRef:    sourceRef,
				TestMetadata: &pb.TestMetadata{Name: "includedtestname"}, // From test result.
				Position:     2,                                          // From Invocation sources.
			})
		})

		Convey(`Update test metadata - position advanced, less metadata fields, metadata row expired`, func() {
			testInvocationID := invocations.ID("inv1")
			sources, sourceRef, refHash := fakeSources(3)
			testutil.MustApply(ctx,
				insert.Invocation(testInvocationID, pb.Invocation_FINALIZED, map[string]any{
					"Realm":   "testproject:testrealm",
					"Sources": spanutil.Compressed(pbutil.MustMarshal(sources))}))
			testutil.MustApply(ctx, insert.TestResultMessages([]*pb.TestResult{{
				Name:         pbutil.TestResultName(string(testInvocationID), "testID", "0"),
				TestMetadata: &pb.TestMetadata{Name: "updatedtestname"},
			}})...)
			testutil.MustApply(ctx, insert.TestMetadata("testproject", "testID", "testrealm", refHash, map[string]any{
				"LastUpdated":  time.Now().Add(-49 * time.Hour),
				"TestMetadata": spanutil.Compressed(pbutil.MustMarshal(fakeFullTestMetadata("testname"))),
				"SourceRef":    spanutil.Compressed(pbutil.MustMarshal(sourceRef)),
				"Position":     int64(2),
			}))

			err := updateTestMetadata(ctx, testInvocationID)
			So(err, ShouldBeNil)
			expected := &testmetadata.TestMetadataRow{
				Project:      "testproject",
				TestID:       "testID",
				RefHash:      refHash,
				SubRealm:     "testrealm",
				SourceRef:    sourceRef,
				TestMetadata: &pb.TestMetadata{Name: "updatedtestname"}, // From test result.
				Position:     3,                                         // From Invocation sources.
			}
			verifyTestMetadata(ctx, spanner.Key{"testproject", "testID", refHash, "testrealm"}, expected)
		})

		Convey(`Update test metadata - commit position advanced, same metadata fields`, func() {
			testInvocationID := invocations.ID("inv1")
			sources, sourceRef, refHash := fakeSources(3)
			testutil.MustApply(ctx,
				insert.Invocation(testInvocationID, pb.Invocation_FINALIZED, map[string]any{
					"Realm":   "testproject:testrealm",
					"Sources": spanutil.Compressed(pbutil.MustMarshal(sources))}))
			testutil.MustApply(ctx, insert.TestResultMessages([]*pb.TestResult{{
				Name:         pbutil.TestResultName(string(testInvocationID), "testID", "0"),
				TestMetadata: fakeFullTestMetadata("updatedtestname"),
			}})...)
			testutil.MustApply(ctx, insert.TestMetadata("testproject", "testID", "testrealm", refHash, map[string]any{
				"LastUpdated":  time.Now().Add(-1 * time.Minute),
				"TestMetadata": spanutil.Compressed(pbutil.MustMarshal(fakeFullTestMetadata("testname"))),
				"SourceRef":    spanutil.Compressed(pbutil.MustMarshal(sourceRef)),
				"Position":     int64(2),
			}))

			err := updateTestMetadata(ctx, testInvocationID)
			So(err, ShouldBeNil)
			expected := &testmetadata.TestMetadataRow{
				Project:      "testproject",
				TestID:       "testID",
				RefHash:      refHash,
				SubRealm:     "testrealm",
				SourceRef:    sourceRef,
				TestMetadata: fakeFullTestMetadata("updatedtestname"), // From test result.
				Position:     3,                                       // From Invocation sources.
			}
			verifyTestMetadata(ctx, spanner.Key{"testproject", "testID", refHash, "testrealm"}, expected)
		})

		Convey(`Update test metadata - same position more metadata fields`, func() {
			testInvocationID := invocations.ID("inv1")
			sources, sourceRef, refHash := fakeSources(2)
			testutil.MustApply(ctx,
				insert.Invocation(testInvocationID, pb.Invocation_FINALIZED, map[string]any{
					"Realm":   "testproject:testrealm",
					"Sources": spanutil.Compressed(pbutil.MustMarshal(sources))}))
			testutil.MustApply(ctx, insert.TestResultMessages([]*pb.TestResult{{
				Name:         pbutil.TestResultName(string(testInvocationID), "testID", "0"),
				TestMetadata: fakeFullTestMetadata("updatedtestname"),
			}})...)
			testutil.MustApply(ctx, insert.TestMetadata("testproject", "testID", "testrealm", refHash, map[string]any{
				"LastUpdated":  time.Now().Add(-1 * time.Minute),
				"TestMetadata": spanutil.Compressed(pbutil.MustMarshal(&pb.TestMetadata{Name: "testname"})),
				"SourceRef":    spanutil.Compressed(pbutil.MustMarshal(sourceRef)),
				"Position":     int64(2),
			}))

			err := updateTestMetadata(ctx, testInvocationID)
			So(err, ShouldBeNil)
			expected := &testmetadata.TestMetadataRow{
				Project:      "testproject",
				TestID:       "testID",
				RefHash:      refHash,
				SubRealm:     "testrealm",
				SourceRef:    sourceRef,
				TestMetadata: fakeFullTestMetadata("updatedtestname"), // From test result.
				Position:     2,                                       // From Invocation sources.
			}
			verifyTestMetadata(ctx, spanner.Key{"testproject", "testID", refHash, "testrealm"}, expected)
		})

		Convey(`No Update - lower position`, func() {
			testInvocationID := invocations.ID("inv1")
			sources, sourceRef, refHash := fakeSources(2)
			testutil.MustApply(ctx,
				insert.Invocation(testInvocationID, pb.Invocation_FINALIZED, map[string]any{
					"Realm":   "testproject:testrealm",
					"Sources": spanutil.Compressed(pbutil.MustMarshal(sources))}))
			testutil.MustApply(ctx, insert.TestResultMessages([]*pb.TestResult{{
				Name:         pbutil.TestResultName(string(testInvocationID), "testID", "0"),
				TestMetadata: fakeFullTestMetadata("updatedtestname"),
			}})...)
			testutil.MustApply(ctx, insert.TestMetadata("testproject", "testID", "testrealm", refHash, map[string]any{
				"LastUpdated":  time.Now().Add(-1 * time.Minute),
				"TestMetadata": spanutil.Compressed(pbutil.MustMarshal(&pb.TestMetadata{Name: "testname"})),
				"SourceRef":    spanutil.Compressed(pbutil.MustMarshal(sourceRef)),
				"Position":     int64(3),
			}))

			err := updateTestMetadata(ctx, testInvocationID)
			So(err, ShouldBeNil)
			expected := &testmetadata.TestMetadataRow{
				Project:      "testproject",
				TestID:       "testID",
				RefHash:      refHash,
				SubRealm:     "testrealm",
				SourceRef:    sourceRef,
				TestMetadata: &pb.TestMetadata{Name: "testname"}, // From the existing test metadata row.
				Position:     2,                                  // From the existing test metadata row.
			}
			verifyTestMetadata(ctx, spanner.Key{"testproject", "testID", refHash, "testrealm"}, expected)
		})

		Convey(`No Update - same position same metadata fields`, func() {
			testInvocationID := invocations.ID("inv1")
			sources, sourceRef, refHash := fakeSources(2)
			testutil.MustApply(ctx,
				insert.Invocation(testInvocationID, pb.Invocation_FINALIZED, map[string]any{
					"Realm":   "testproject:testrealm",
					"Sources": spanutil.Compressed(pbutil.MustMarshal(sources))}))
			testutil.MustApply(ctx, insert.TestResultMessages([]*pb.TestResult{{
				Name:         pbutil.TestResultName(string(testInvocationID), "testID", "0"),
				TestMetadata: &pb.TestMetadata{Name: "updatedTestname"},
			}})...)
			testutil.MustApply(ctx, insert.TestMetadata("testproject", "testID", "testrealm", refHash, map[string]any{
				"LastUpdated":  time.Now().Add(-1 * time.Minute),
				"TestMetadata": spanutil.Compressed(pbutil.MustMarshal(&pb.TestMetadata{Name: "testname"})),
				"SourceRef":    spanutil.Compressed(pbutil.MustMarshal(sourceRef)),
				"Position":     int64(2),
			}))

			err := updateTestMetadata(ctx, testInvocationID)
			So(err, ShouldBeNil)
			expected := &testmetadata.TestMetadataRow{
				Project:      "testproject",
				TestID:       "testID",
				RefHash:      refHash,
				SubRealm:     "testrealm",
				SourceRef:    sourceRef,
				TestMetadata: &pb.TestMetadata{Name: "testname"}, // From the existing test metadata row.
				Position:     2,                                  // From the existing test metadata row.
			}
			verifyTestMetadata(ctx, spanner.Key{"testproject", "testID", refHash, "testrealm"}, expected)
		})

		Convey(`No Update -  position advance and less metadata fields`, func() {
			testInvocationID := invocations.ID("inv1")
			sources, sourceRef, refHash := fakeSources(3)
			testutil.MustApply(ctx,
				insert.Invocation(testInvocationID, pb.Invocation_FINALIZED, map[string]any{
					"Realm":   "testproject:testrealm",
					"Sources": spanutil.Compressed(pbutil.MustMarshal(sources))}))
			testutil.MustApply(ctx, insert.TestResultMessages([]*pb.TestResult{{
				Name:         pbutil.TestResultName(string(testInvocationID), "testID", "0"),
				TestMetadata: &pb.TestMetadata{Name: "updatedTestname"},
			}})...)
			testutil.MustApply(ctx, insert.TestMetadata("testproject", "testID", "testrealm", refHash, map[string]any{
				"LastUpdated":  time.Now().Add(-1 * time.Minute),
				"TestMetadata": spanutil.Compressed(pbutil.MustMarshal(fakeFullTestMetadata("testname"))),
				"SourceRef":    spanutil.Compressed(pbutil.MustMarshal(sourceRef)),
				"Position":     int64(2),
			}))

			err := updateTestMetadata(ctx, testInvocationID)
			So(err, ShouldBeNil)
			expected := &testmetadata.TestMetadataRow{
				Project:      "testproject",
				TestID:       "testID",
				RefHash:      refHash,
				SubRealm:     "testrealm",
				SourceRef:    sourceRef,
				TestMetadata: fakeFullTestMetadata("testname"), // From the existing test metadata row.
				Position:     2,                                // From the existing test metadata row.
			}
			verifyTestMetadata(ctx, spanner.Key{"testproject", "testID", refHash, "testrealm"}, expected)
		})
	})
}

func fakeSources(position uint64) (sources *pb.Sources, sourceRef *pb.SourceRef, refHash []byte) {
	sources = &pb.Sources{
		GitilesCommit: &pb.GitilesCommit{
			Host:       "testHost",
			Project:    "testProject",
			Ref:        "TestRef",
			CommitHash: "TestCommitHash",
			Position:   position,
		},
		IsDirty: false}
	sourceRef = &pb.SourceRef{
		System: pb.SourceRef_GIT,
		Git: &pb.GitReference{
			Host:    sources.GitilesCommit.Host,
			Project: sources.GitilesCommit.Project,
			Ref:     sources.GitilesCommit.Ref,
		},
	}
	refHash, err := pbutil.RefHash(sourceRef)
	So(err, ShouldBeNil)
	return sources, sourceRef, refHash
}

func fakeFullTestMetadata(testname string) *pb.TestMetadata {
	return &pb.TestMetadata{
		Name: testname,
		Location: &pb.TestLocation{
			Repo:     "testrepo",
			FileName: "testFileName",
			Line:     10,
		},
		BugComponent: &pb.BugComponent{
			System: &pb.BugComponent_IssueTracker{
				IssueTracker: &pb.IssueTrackerComponent{
					ComponentId: 100,
				},
			},
		},
	}
}
