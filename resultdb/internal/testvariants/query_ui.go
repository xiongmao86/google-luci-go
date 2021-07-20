// Copyright 2021 The LUCI Authors.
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

// Temporary copy of query.go to help an easy transition from the private RPC
// the the public one.
// TODO(crbug.com/1186480) Remove after the traffic is fully migrated to
// the published RPC.

package testvariants

import (
	"context"

	"cloud.google.com/go/spanner"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/trace"

	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/pagination"
	uipb "go.chromium.org/luci/resultdb/internal/proto/ui"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/internal/testresults"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

// QueryUI specifies test variants to fetch.
type QueryUI struct {
	InvocationIDs invocations.IDSet
	Predicate     *uipb.TestVariantPredicate
	PageSize      int // must be positive
	// Consists of test variant status, test id and variant hash.
	PageToken string

	decompressBuf []byte                 // buffer for decompressing blobs
	params        map[string]interface{} // query parameters
}

func (q *QueryUI) decompressText(src []byte) (string, error) {
	if len(src) == 0 {
		return "", nil
	}
	var err error
	if q.decompressBuf, err = spanutil.Decompress(src, q.decompressBuf); err != nil {
		return "", err
	}
	return string(q.decompressBuf), nil
}

func (q *QueryUI) toTestResultProto(r *tvResult, testID string) (*pb.TestResult, error) {
	tr := &pb.TestResult{
		Name:     pbutil.TestResultName(string(invocations.IDFromRowID(r.InvocationID)), testID, r.ResultID),
		ResultId: r.ResultID,
		Status:   pb.TestStatus(r.Status),
	}
	if r.StartTime.Valid {
		tr.StartTime = pbutil.MustTimestampProto(r.StartTime.Time)
	}
	testresults.PopulateExpectedField(tr, r.IsUnexpected)
	testresults.PopulateDurationField(tr, r.RunDurationUsec)

	var err error
	if tr.SummaryHtml, err = q.decompressText(r.SummaryHTML); err != nil {
		return nil, err
	}

	// Populate Tags.
	tr.Tags = make([]*pb.StringPair, len(r.Tags))
	for i, p := range r.Tags {
		if tr.Tags[i], err = pbutil.StringPairFromString(p); err != nil {
			return nil, err
		}
	}

	return tr, nil
}

func (q *QueryUI) queryTestVariantsWithUnexpectedResults(ctx context.Context, f func(*uipb.TestVariant) error) (err error) {
	ctx, ts := trace.StartSpan(ctx, "testvariants.Query.run")
	ts.Attribute("cr.dev/invocations", len(q.InvocationIDs))
	defer func() { ts.End(err) }()

	if q.PageSize < 0 {
		panic("PageSize < 0")
	}

	st, err := spanutil.GenerateStatement(testVariantsWithUnexpectedResultsSQLTmpl, map[string]interface{}{
		"StatusFilter": q.Predicate.GetStatus() != 0,
	})
	if err != nil {
		return
	}
	st.Params = q.params
	st.Params["limit"] = q.PageSize
	st.Params["testResultLimit"] = testResultLimit

	var b spanutil.Buffer
	return spanutil.Query(ctx, st, func(row *spanner.Row) error {
		tv := &uipb.TestVariant{}
		var tvStatus int64
		var results []*tvResult
		var exoExplanationHtmls [][]byte
		var tmd spanutil.Compressed
		if err := b.FromSpanner(row, &tv.TestId, &tv.VariantHash, &tv.Variant, &tmd, &tvStatus, &results, &exoExplanationHtmls); err != nil {
			return err
		}

		tv.Status = uipb.TestVariantStatus(tvStatus)
		if tv.Status == uipb.TestVariantStatus_EXPECTED {
			panic("query of test variants with unexpected results returned a test variant with only expected results.")
		}

		if err := populateTestMetadataUI(tv, tmd); err != nil {
			return errors.Annotate(err, "error unmarshalling test_metadata for %s", tv.TestId).Err()
		}

		// Populate tv.Results
		tv.Results = make([]*uipb.TestResultBundle, len(results))
		for i, r := range results {
			tr, err := q.toTestResultProto(r, tv.TestId)
			if err != nil {
				return err
			}
			tv.Results[i] = &uipb.TestResultBundle{
				Result: tr,
			}
		}

		// Populate tv.Exonerations
		if len(exoExplanationHtmls) == 0 {
			return f(tv)
		}

		tv.Exonerations = make([]*pb.TestExoneration, len(exoExplanationHtmls))
		for i, ex := range exoExplanationHtmls {
			tv.Exonerations[i] = &pb.TestExoneration{}
			if tv.Exonerations[i].ExplanationHtml, err = q.decompressText(ex); err != nil {
				return err
			}
		}
		return f(tv)
	})
}

func (q *QueryUI) queryTestResults(ctx context.Context, limit int, f func(*pb.TestResult, spanutil.Compressed) error) (err error) {
	ctx, ts := trace.StartSpan(ctx, "testvariants.Query.queryTestResults")
	ts.Attribute("cr.dev/invocations", len(q.InvocationIDs))
	defer func() { ts.End(err) }()
	st := spanner.Statement{SQL: allTestResultsSQL, Params: q.params}
	st.Params["limit"] = limit

	var b spanutil.Buffer
	var summaryHTML spanutil.Compressed
	return spanutil.Query(ctx, st, func(row *spanner.Row) error {
		var invID invocations.ID
		var maybeUnexpected spanner.NullBool
		var micros spanner.NullInt64
		var tmd spanutil.Compressed
		tr := &pb.TestResult{}
		err := b.FromSpanner(
			row, &tr.TestId, &tr.VariantHash, &tr.Variant, &tmd,
			&invID, &tr.ResultId, &maybeUnexpected, &tr.Status, &tr.StartTime,
			&micros, &summaryHTML, &tr.Tags,
		)

		if err != nil {
			return err
		}
		tr.Name = pbutil.TestResultName(string(invID), tr.TestId, tr.ResultId)
		tr.SummaryHtml = string(summaryHTML)
		testresults.PopulateExpectedField(tr, maybeUnexpected)
		testresults.PopulateDurationField(tr, micros)

		return f(tr, tmd)
	})
}

func (q *QueryUI) fetchTestVariantsWithOnlyExpectedResults(ctx context.Context) (tvs []*uipb.TestVariant, nextPageToken string, err error) {
	tvs = make([]*uipb.TestVariant, 0, q.PageSize)
	// Number of the total test results returned by the query.
	trLen := 0

	type tvId struct {
		TestId      string
		VariantHash string
	}
	// The last test variant we have completely processed.
	var lastProcessedTV tvId

	// The test variant we're processing right now.
	// It will be appended to tvs when all of its results are processed unless
	// it has unexpected results.
	var current *uipb.TestVariant
	var currentOnlyExpected bool
	// Query q.PageSize+1 test results for test variants with
	// only expected results, so that in the case of all test results are
	// expected in that page, we will return q.PageSize test variants instead of
	// q.PageSize-1.
	pageSize := q.PageSize + 1
	err = q.queryTestResults(ctx, pageSize, func(tr *pb.TestResult, tmd spanutil.Compressed) error {
		trLen++
		if current != nil {
			if current.TestId == tr.TestId && current.VariantHash == tr.VariantHash {
				if len(current.Results) < testResultLimit {
					current.Results = append(current.Results, &uipb.TestResultBundle{
						Result: tr,
					})
				}
				currentOnlyExpected = currentOnlyExpected && tr.Expected
				return nil
			}

			// Different TestId or VariantHash from current, so all test results of
			// current have been processed.
			lastProcessedTV.TestId = current.TestId
			lastProcessedTV.VariantHash = current.VariantHash
			if currentOnlyExpected {
				tvs = append(tvs, current)
			}
		}

		// New test variant.
		current = &uipb.TestVariant{
			TestId:      tr.TestId,
			VariantHash: tr.VariantHash,
			Variant:     tr.Variant,
			Status:      uipb.TestVariantStatus_EXPECTED,
			Results: []*uipb.TestResultBundle{
				{
					Result: tr,
				},
			},
		}
		currentOnlyExpected = tr.Expected
		if err := populateTestMetadataUI(current, tmd); err != nil {
			return errors.Annotate(err, "error unmarshalling test_metadata for %s", current.TestId).Err()
		}
		return nil
	})

	switch {
	case err != nil:
		tvs = nil
	case trLen < pageSize && currentOnlyExpected:
		// We have exhausted the test results, add current to tvs.
		tvs = append(tvs, current)
	case trLen == pageSize && !currentOnlyExpected:
		// Got page size of test results, need to return the next page token.
		// And current has unexpected results, skip it in the next page.
		nextPageToken = pagination.Token(uipb.TestVariantStatus_EXPECTED.String(), current.TestId, current.VariantHash)
	case trLen == pageSize:
		// In this page current only has expected results, but we're not sure if
		// we have exhausted its test results or not. Calculate the token using lastProcessedTV.
		nextPageToken = pagination.Token(uipb.TestVariantStatus_EXPECTED.String(), lastProcessedTV.TestId, lastProcessedTV.VariantHash)
	}

	return
}

// Fetch returns a page of test variants matching q.
// Returned test variants are ordered by test variant status, test ID and variant hash.
func (q *QueryUI) Fetch(ctx context.Context) (tvs []*uipb.TestVariant, nextPageToken string, err error) {
	if q.PageSize <= 0 {
		panic("PageSize <= 0")
	}

	q.params = map[string]interface{}{
		"invIDs":              q.InvocationIDs,
		"skipStatus":          int(pb.TestStatus_SKIP),
		"unexpected":          int(uipb.TestVariantStatus_UNEXPECTED),
		"unexpectedlySkipped": int(uipb.TestVariantStatus_UNEXPECTEDLY_SKIPPED),
		"flaky":               int(uipb.TestVariantStatus_FLAKY),
		"exonerated":          int(uipb.TestVariantStatus_EXONERATED),
		"expected":            int(uipb.TestVariantStatus_EXPECTED),
		"status":              int(q.Predicate.GetStatus()),
	}

	var expected bool
	switch parts, err := pagination.ParseToken(q.PageToken); {
	case err != nil:
		return nil, "", err
	case len(parts) == 0:
		expected = false
		q.params["afterTvStatus"] = 0
		q.params["afterTestId"] = ""
		q.params["afterVariantHash"] = ""
	case len(parts) != 3:
		return nil, "", pagination.InvalidToken(errors.Reason("expected 3 components, got %q", parts).Err())
	default:
		status, ok := uipb.TestVariantStatus_value[parts[0]]
		if !ok {
			return nil, "", pagination.InvalidToken(errors.Reason("unrecognized test variant status: %q", parts[0]).Err())
		}
		expected = uipb.TestVariantStatus(status) == uipb.TestVariantStatus_EXPECTED
		q.params["afterTvStatus"] = int(status)
		q.params["afterTestId"] = parts[1]
		q.params["afterVariantHash"] = parts[2]
	}

	if q.Predicate.GetStatus() == uipb.TestVariantStatus_EXPECTED {
		expected = true
	}

	if expected {
		return q.fetchTestVariantsWithOnlyExpectedResults(ctx)
	}

	tvs = make([]*uipb.TestVariant, 0, q.PageSize)
	// Fetch test variants with unexpected results.
	err = q.queryTestVariantsWithUnexpectedResults(ctx, func(tv *uipb.TestVariant) error {
		tvs = append(tvs, tv)
		return nil
	})
	switch {
	case err != nil:
		tvs = nil
	case len(tvs) < q.PageSize && q.Predicate.GetStatus() != 0:
		// The query is for test variants with specific status, so the query reaches
		// to its last results already.
	case len(tvs) < q.PageSize:
		// If we got less than one page of test variants with unexpected results,
		// and the query is not for test variants with specific status,
		// compute the nextPageToken for test variants with only expected results.
		nextPageToken = pagination.Token(uipb.TestVariantStatus_EXPECTED.String(), "", "")
	default:
		last := tvs[q.PageSize-1]
		nextPageToken = pagination.Token(last.Status.String(), last.TestId, last.VariantHash)
	}

	return
}

func populateTestMetadataUI(tv *uipb.TestVariant, tmd spanutil.Compressed) error {
	if len(tmd) == 0 {
		return nil
	}

	tv.TestMetadata = &pb.TestMetadata{}
	return proto.Unmarshal(tmd, tv.TestMetadata)
}
