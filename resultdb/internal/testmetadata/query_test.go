// Copyright 2019 The LUCI Authors.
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

package testmetadata

import (
	"sort"
	"testing"
	"time"

	"cloud.google.com/go/spanner"
	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/span"
	"google.golang.org/grpc/codes"
)

func TestReadTestMetadata(t *testing.T) {
	Convey(`ReadTestMetadata`, t, func() {
		ctx := testutil.SpannerTestContext(t)
		sourceRef := &pb.SourceRef{
			System: &pb.SourceRef_Gitiles{
				Gitiles: &pb.GitilesRef{
					Host:    "testhost",
					Project: "testproject",
					Ref:     "testref",
				},
			}}
		hash := pbutil.RefHash(sourceRef)
		tmr := TestMetadataRow{
			Project:      "testproject",
			TestID:       "test1",
			RefHash:      hash,
			SubRealm:     "testrealm",
			LastUpdated:  time.Time{},
			TestMetadata: &pb.TestMetadata{},
			Position:     0,
		}
		run := func(opts ReadTestMetadataOptions) (rows []*TestMetadataRow, err error) {
			ctx, cancel := span.ReadOnlyTransaction(ctx)
			defer cancel()
			rows = make([]*TestMetadataRow, 0)
			err = ReadTestMetadata(ctx, opts, func(tmd *TestMetadataRow) error {
				rows = append(rows, tmd)
				return nil
			})
			return rows, err
		}
		Convey(`Does not fetch test metadata from other test, source ref or realm`, func() {
			tmr2 := tmr
			tmr2.TestID = "test3"
			tmr3 := tmr
			tmr3.TestID = "test2"
			tmr4 := tmr
			tmr4.SubRealm = "othertestrealm"
			tmr5 := tmr
			tmr5.RefHash = []byte("hash2")
			tmr6 := tmr
			tmr6.Project = "otherproject"
			testutil.MustApply(ctx, insertTestMetadataRows([]*TestMetadataRow{&tmr, &tmr2, &tmr3, &tmr4, &tmr5, &tmr6})...)
			opts := ReadTestMetadataOptions{
				Project:   "testproject",
				TestIDs:   []string{"test1", "test2"},
				SourceRef: sourceRef,
				SubRealm:  "testrealm",
			}

			actual, err := run(opts)
			So(err, ShouldBeNil)
			So(actual, ShouldHaveLength, 2)
			verify(actual, []*TestMetadataRow{&tmr, &tmr3}, true)
		})
	})
}

func TestQueryTestMetadata(t *testing.T) {
	Convey(`QueryTestMetadata`, t, func() {

		ctx := testutil.SpannerTestContext(t)
		q := &Query{
			Project:   "testproject",
			Predicate: &pb.TestMetadataPredicate{TestIds: []string{"test1"}},
			SubRealms: []string{"testrealm1", "testrealm2"},
			PageSize:  100,
		}
		fetch := func(q *Query) (trs []*TestMetadataRow, token string, err error) {
			ctx, cancel := span.ReadOnlyTransaction(ctx)
			defer cancel()
			return q.Fetch(ctx)
		}
		mustFetch := func(q *Query) (trs []*TestMetadataRow, token string) {
			trs, token, err := fetch(q)
			So(err, ShouldBeNil)
			return
		}
		tmr := TestMetadataRow{
			Project:      "testproject",
			TestID:       "test1",
			RefHash:      []byte{uint8(0)},
			SubRealm:     "testrealm1",
			TestMetadata: &pb.TestMetadata{},
		}
		Convey(`Returns correct rows`, func() {
			otherProjectRow := tmr
			otherProjectRow.RefHash = []byte{uint8(1)}
			otherProjectRow.Project = "otherProject"

			otherTestRow := tmr
			otherTestRow.RefHash = []byte{uint8(2)}
			otherTestRow.TestID = "othertest"

			noPermRealmRow := tmr
			noPermRealmRow.RefHash = []byte{uint8(4)}
			noPermRealmRow.SubRealm = "testrealm3"

			expectedRow1 := tmr
			expectedRow2 := tmr
			expectedRow2.RefHash = []byte{uint8(3)}
			expectedRow2.SubRealm = "testrealm2"

			testutil.MustApply(ctx, insertTestMetadataRows([]*TestMetadataRow{&expectedRow1, &otherProjectRow, &otherTestRow, &expectedRow2, &noPermRealmRow})...)

			actual, token := mustFetch(q)
			So(token, ShouldEqual, "")
			verify(actual, []*TestMetadataRow{&expectedRow1, &expectedRow2}, false)
		})

		Convey(`Paging`, func() {
			makeTestMetadataWithSubRealm := func(subRealm string, size int) []*TestMetadataRow {
				rows := make([]*TestMetadataRow, size)
				for i := range rows {
					rows[i] = &TestMetadataRow{
						Project:      "testproject",
						TestID:       "test1",
						RefHash:      []byte{uint8(i)},
						SubRealm:     subRealm,
						TestMetadata: &pb.TestMetadata{},
					}
				}
				return rows
			}
			realm1Rows := makeTestMetadataWithSubRealm("testrealm1", 5)
			realm2Rows := makeTestMetadataWithSubRealm("testrealm2", 7) // 2 more rows with different refHash.

			testutil.MustApply(ctx, insertTestMetadataRows(realm1Rows)...)
			testutil.MustApply(ctx, insertTestMetadataRows(realm2Rows)...)

			mustReadPage := func(pageToken string, pageSize int, expected []*TestMetadataRow) string {
				q2 := q
				q2.PageToken = pageToken
				q2.PageSize = pageSize
				actual, token := mustFetch(q2)
				verify(actual, expected, false)
				return token
			}

			Convey(`All results`, func() {
				token := mustReadPage("", 8, append(realm1Rows, realm2Rows[5:]...))
				So(token, ShouldEqual, "")
			})

			Convey(`With pagination`, func() {
				token := mustReadPage("", 1, realm1Rows[:1]) // From lower subRealm.
				So(token, ShouldNotEqual, "")

				token = mustReadPage(token, 4, realm1Rows[1:5]) // From lower subRealm.
				So(token, ShouldNotEqual, "")

				token = mustReadPage(token, 2, realm2Rows[5:]) // From higher subReam.
				So(token, ShouldNotEqual, "")

				token = mustReadPage(token, 1, nil)
				So(token, ShouldEqual, "")
			})

			Convey(`Bad token`, func() {
				ctx, cancel := span.ReadOnlyTransaction(ctx)
				defer cancel()

				Convey(`From bad position`, func() {
					q.PageToken = "CgVoZWxsbw=="
					_, _, err := q.Fetch(ctx)
					So(err, ShouldHaveAppStatus, codes.InvalidArgument, "invalid page_token")
				})

				Convey(`From decoding`, func() {
					q.PageToken = "%%%"
					_, _, err := q.Fetch(ctx)
					So(err, ShouldHaveAppStatus, codes.InvalidArgument, "invalid page_token")
				})
			})

		})
	})
}

func verify(actual, expected []*TestMetadataRow, sortRows bool) {
	So(actual, ShouldHaveLength, len(expected))
	if sortRows {
		sortM(actual)
		sortM(expected)
	}
	for i, row := range actual {
		expectedRow := *expected[i]
		// ShouldResemble does not work on struct with nested proto buffer.
		// So we compare each proto field separately.
		So(row.TestMetadata, ShouldResembleProto, expectedRow.TestMetadata)
		So(row.SourceRef, ShouldResembleProto, expectedRow.SourceRef)
		cloneActual := *row
		cloneActual.TestMetadata = nil
		cloneActual.SourceRef = nil
		expectedRow.TestMetadata = nil
		expectedRow.SourceRef = nil
		cloneActual.LastUpdated = time.Time{}
		expectedRow.LastUpdated = time.Time{}
		So(cloneActual, ShouldResemble, expectedRow)
	}
}

func sortM(testMetadataRows []*TestMetadataRow) {
	combineKey := func(row *TestMetadataRow) string {
		return row.Project + "\n" + row.TestID + "\n" + string(row.RefHash) + "\n" + row.SubRealm
	}
	sort.Slice(testMetadataRows, func(i, j int) bool {
		return combineKey(testMetadataRows[i]) < combineKey(testMetadataRows[j])
	})
}

func insertTestMetadataRows(rows []*TestMetadataRow) []*spanner.Mutation {
	ms := make([]*spanner.Mutation, len(rows))
	for i, row := range rows {
		mutMap := map[string]any{
			"Project":      row.Project,
			"TestId":       row.TestID,
			"SubRealm":     row.SubRealm,
			"RefHash":      row.RefHash,
			"LastUpdated":  row.LastUpdated,
			"TestMetadata": spanutil.Compressed(pbutil.MustMarshal(row.TestMetadata)),
			"SourceRef":    spanutil.Compressed(pbutil.MustMarshal(row.SourceRef)),
			"Position":     int64(row.Position),
		}
		ms[i] = spanutil.InsertMap("TestMetadata", mutMap)
	}
	return ms
}
