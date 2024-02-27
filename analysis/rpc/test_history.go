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

package rpc

import (
	"context"
	"fmt"
	"strconv"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/errors"
	gitilespb "go.chromium.org/luci/common/proto/gitiles"
	"go.chromium.org/luci/grpc/appstatus"
	rdbpbutil "go.chromium.org/luci/resultdb/pbutil"
	"go.chromium.org/luci/resultdb/rdbperms"
	"go.chromium.org/luci/server/auth/realms"
	"go.chromium.org/luci/server/span"

	"go.chromium.org/luci/analysis/internal/gitiles"
	"go.chromium.org/luci/analysis/internal/pagination"
	"go.chromium.org/luci/analysis/internal/perms"
	"go.chromium.org/luci/analysis/internal/testresults"
	"go.chromium.org/luci/analysis/internal/testverdicts"
	"go.chromium.org/luci/analysis/pbutil"
	pb "go.chromium.org/luci/analysis/proto/v1"
)

func init() {
	rdbperms.PermListTestResults.AddFlags(realms.UsedInQueryRealms)
	rdbperms.PermListTestExonerations.AddFlags(realms.UsedInQueryRealms)
}

type TestVerdictClient interface {
	ReadTestVerdictsPerSourcePosition(ctx context.Context, options testverdicts.ReadTestVerdictsPerSourcePositionOptions) ([]*testverdicts.CommitWithVerdicts, error)
}

var pageSizeLimiter = pagination.PageSizeLimiter{
	Default: 100,
	Max:     1000,
}

// testHistoryServer implements pb.TestHistoryServer.
type testHistoryServer struct {
	testVerdictClient TestVerdictClient
}

// NewTestHistoryServer returns a new pb.TestHistoryServer.
func NewTestHistoryServer(tvc TestVerdictClient) pb.TestHistoryServer {
	return &pb.DecoratedTestHistory{
		Service:  &testHistoryServer{testVerdictClient: tvc},
		Postlude: gRPCifyAndLogPostlude,
	}
}

// Retrieves test verdicts for a given test ID in a given project and in a given
// range of time.
func (s *testHistoryServer) Query(ctx context.Context, req *pb.QueryTestHistoryRequest) (*pb.QueryTestHistoryResponse, error) {
	if err := validateQueryTestHistoryRequest(req); err != nil {
		return nil, invalidArgumentError(err)
	}

	subRealms, err := perms.QuerySubRealmsNonEmpty(ctx, req.Project, req.Predicate.SubRealm, nil, perms.ListTestResultsAndExonerations...)
	if err != nil {
		return nil, err
	}

	pageSize := int(pageSizeLimiter.Adjust(req.PageSize))
	opts := testresults.ReadTestHistoryOptions{
		Project:                 req.Project,
		TestID:                  req.TestId,
		SubRealms:               subRealms,
		VariantPredicate:        req.Predicate.VariantPredicate,
		SubmittedFilter:         req.Predicate.SubmittedFilter,
		TimeRange:               req.Predicate.PartitionTimeRange,
		ExcludeBisectionResults: !req.Predicate.IncludeBisectionResults,
		PageSize:                pageSize,
		PageToken:               req.PageToken,
	}

	verdicts, nextPageToken, err := testresults.ReadTestHistory(span.Single(ctx), opts)
	if err != nil {
		return nil, err
	}

	return &pb.QueryTestHistoryResponse{
		Verdicts:      verdicts,
		NextPageToken: nextPageToken,
	}, nil
}

func validateQueryTestHistoryRequest(req *pb.QueryTestHistoryRequest) error {
	if err := pbutil.ValidateProject(req.GetProject()); err != nil {
		return errors.Annotate(err, "project").Err()
	}
	if err := rdbpbutil.ValidateTestID(req.TestId); err != nil {
		return errors.Annotate(err, "test_id").Err()
	}

	if err := pbutil.ValidateTestVerdictPredicate(req.GetPredicate()); err != nil {
		return errors.Annotate(err, "predicate").Err()
	}

	if err := pagination.ValidatePageSize(req.GetPageSize()); err != nil {
		return errors.Annotate(err, "page_size").Err()
	}

	return nil
}

// Retrieves a summary of test verdicts for a given test ID in a given project
// and in a given range of times.
func (s *testHistoryServer) QueryStats(ctx context.Context, req *pb.QueryTestHistoryStatsRequest) (*pb.QueryTestHistoryStatsResponse, error) {
	if err := validateQueryTestHistoryStatsRequest(req); err != nil {
		return nil, invalidArgumentError(err)
	}

	subRealms, err := perms.QuerySubRealmsNonEmpty(ctx, req.Project, req.Predicate.SubRealm, nil, perms.ListTestResultsAndExonerations...)
	if err != nil {
		return nil, err
	}

	pageSize := int(pageSizeLimiter.Adjust(req.PageSize))
	opts := testresults.ReadTestHistoryOptions{
		Project:                 req.Project,
		TestID:                  req.TestId,
		SubRealms:               subRealms,
		VariantPredicate:        req.Predicate.VariantPredicate,
		SubmittedFilter:         req.Predicate.SubmittedFilter,
		TimeRange:               req.Predicate.PartitionTimeRange,
		ExcludeBisectionResults: !req.Predicate.IncludeBisectionResults,
		PageSize:                pageSize,
		PageToken:               req.PageToken,
	}

	groups, nextPageToken, err := testresults.ReadTestHistoryStats(span.Single(ctx), opts)
	if err != nil {
		return nil, err
	}

	return &pb.QueryTestHistoryStatsResponse{
		Groups:        groups,
		NextPageToken: nextPageToken,
	}, nil
}

func validateQueryTestHistoryStatsRequest(req *pb.QueryTestHistoryStatsRequest) error {
	if err := pbutil.ValidateProject(req.GetProject()); err != nil {
		return errors.Annotate(err, "project").Err()
	}
	if err := rdbpbutil.ValidateTestID(req.TestId); err != nil {
		return errors.Annotate(err, "test_id").Err()
	}

	if err := pbutil.ValidateTestVerdictPredicate(req.GetPredicate()); err != nil {
		return errors.Annotate(err, "predicate").Err()
	}

	if err := pagination.ValidatePageSize(req.GetPageSize()); err != nil {
		return errors.Annotate(err, "page_size").Err()
	}

	return nil
}

// Retrieves variants for a given test ID in a given project that were recorded
// in the past 90 days.
func (*testHistoryServer) QueryVariants(ctx context.Context, req *pb.QueryVariantsRequest) (*pb.QueryVariantsResponse, error) {
	if err := validateQueryVariantsRequest(req); err != nil {
		return nil, invalidArgumentError(err)
	}

	subRealms, err := perms.QuerySubRealmsNonEmpty(ctx, req.Project, req.SubRealm, nil, rdbperms.PermListTestResults)
	if err != nil {
		return nil, err
	}

	pageSize := int(pageSizeLimiter.Adjust(req.PageSize))
	opts := testresults.ReadVariantsOptions{
		SubRealms:        subRealms,
		VariantPredicate: req.VariantPredicate,
		PageSize:         pageSize,
		PageToken:        req.PageToken,
	}

	variants, nextPageToken, err := testresults.ReadVariants(span.Single(ctx), req.GetProject(), req.GetTestId(), opts)
	if err != nil {
		return nil, err
	}

	return &pb.QueryVariantsResponse{
		Variants:      variants,
		NextPageToken: nextPageToken,
	}, nil
}

func validateQueryVariantsRequest(req *pb.QueryVariantsRequest) error {
	if err := pbutil.ValidateProject(req.GetProject()); err != nil {
		return errors.Annotate(err, "project").Err()
	}
	if err := rdbpbutil.ValidateTestID(req.TestId); err != nil {
		return errors.Annotate(err, "test_id").Err()
	}
	if req.SubRealm != "" {
		if err := realms.ValidateRealmName(req.SubRealm, realms.ProjectScope); err != nil {
			return errors.Annotate(err, "sub_realm").Err()
		}
	}

	if err := pagination.ValidatePageSize(req.GetPageSize()); err != nil {
		return errors.Annotate(err, "page_size").Err()
	}

	if req.GetVariantPredicate() != nil {
		if err := pbutil.ValidateVariantPredicate(req.GetVariantPredicate()); err != nil {
			return errors.Annotate(err, "predicate").Err()
		}
	}

	return nil
}

// QueryTests finds all test IDs that contain the given substring in a given
// project that were recorded in the past 90 days.
func (*testHistoryServer) QueryTests(ctx context.Context, req *pb.QueryTestsRequest) (*pb.QueryTestsResponse, error) {
	if err := validateQueryTestsRequest(req); err != nil {
		return nil, invalidArgumentError(err)
	}

	subRealms, err := perms.QuerySubRealmsNonEmpty(ctx, req.Project, req.SubRealm, nil, rdbperms.PermListTestResults)
	if err != nil {
		return nil, err
	}

	pageSize := int(pageSizeLimiter.Adjust(req.PageSize))
	opts := testresults.QueryTestsOptions{
		SubRealms: subRealms,
		PageSize:  pageSize,
		PageToken: req.GetPageToken(),
	}

	testIDs, nextPageToken, err := testresults.QueryTests(span.Single(ctx), req.Project, req.TestIdSubstring, opts)
	if err != nil {
		return nil, err
	}

	return &pb.QueryTestsResponse{
		TestIds:       testIDs,
		NextPageToken: nextPageToken,
	}, nil
}

func validateQueryTestsRequest(req *pb.QueryTestsRequest) error {
	if err := pbutil.ValidateProject(req.GetProject()); err != nil {
		return errors.Annotate(err, "project").Err()
	}
	if err := validateTestIDPart(req.TestIdSubstring); err != nil {
		return errors.Annotate(err, "test_id_substring").Err()
	}
	if req.SubRealm != "" {
		if err := realms.ValidateRealmName(req.SubRealm, realms.ProjectScope); err != nil {
			return errors.Annotate(err, "sub_realm").Err()
		}
	}

	if err := pagination.ValidatePageSize(req.GetPageSize()); err != nil {
		return errors.Annotate(err, "page_size").Err()
	}

	return nil
}

func validateTestIDPart(testIDPart string) error {
	if testIDPart == "" {
		return errors.Reason("unspecified").Err()
	}
	if len(testIDPart) > 512 {
		return errors.Reason("length exceeds 512 bytes").Err()
	}
	if !utf8.ValidString(testIDPart) {
		return errors.Reason("not a valid utf8 string").Err()
	}
	if !norm.NFC.IsNormalString(testIDPart) {
		return errors.Reason("not in unicode normalized form C").Err()
	}
	for i, rune := range testIDPart {
		if !unicode.IsPrint(rune) {
			return fmt.Errorf("non-printable rune %+q at byte index %d", rune, i)
		}
	}
	return nil
}

// QuerySourcePositionsVerdicts returns commits and the test verdicts at these commits, starting from a source position.
func (s *testHistoryServer) QuerySourcePositionsVerdicts(ctx context.Context, req *pb.QuerySourcePositionsVerdictsRequest) (*pb.QuerySourcePositionsVerdictsResponse, error) {
	allowedRealms, err := perms.QueryRealmsNonEmpty(ctx, req.Project, nil, perms.ListTestResultsAndExonerations...)
	if err != nil {
		return nil, err
	}
	if err := validateQuerySourcePositionsVerdictsRequest(req); err != nil {
		return nil, invalidArgumentError(err)
	}
	pageSize := int64(pageSizeLimiter.Adjust(req.PageSize))
	startPosition := req.StartSourcePosition
	if req.PageToken != "" {
		startPosition, err = parseQuerySourcePositionsVerdictsPageToken(req.PageToken)
		if err != nil {
			return nil, err
		}
	}
	options := testverdicts.ReadTestVerdictsPerSourcePositionOptions{
		Project:       req.Project,
		TestID:        req.TestId,
		VariantHash:   req.VariantHash,
		RefHash:       req.RefHash,
		AllowedRealms: allowedRealms,
		// This query aggregate over source position so that there is at most one row per source position.
		// With the following setting of PositionMustGreater and NumCommits, the largest source position in the query result must
		// greater than startPosition unless no such commit exists.
		PositionMustGreater: startPosition - pageSize,
		NumCommits:          pageSize,
	}
	commitsWithVerdicts, err := s.testVerdictClient.ReadTestVerdictsPerSourcePosition(ctx, options)
	if err != nil {
		return nil, errors.Annotate(err, "read test verdicts from BigQuery").Err()
	}
	// Gitiles log requires us to supply a commit hash to fetch a commit log.
	// Ideally, if we know the commit hash of the requested startPosition, we can just
	// call gitiles with that, and page (backwards) through the commit history.
	// However, as test verdicts are spare, we may not have the commit hash for the given startPosition.
	// Therefore, we need to find the commit which is the closest to the startPosition
	// but equal to or after startPosition (call it closestAfterCommit), so that we can call gitiles with that commit hash.
	// Commits starts from startPosition will be at offset (closestAfterCommitPosition - startPosition) in the gitiles response.
	closestAfterCommitHash, offset, exist := closestAfterCommit(startPosition, commitsWithVerdicts)
	if !exist {
		return nil, appstatus.Errorf(codes.NotFound, "no commit at or after the requested start position")
	}

	// We want to get (pagesize + offset) commits start from the closestAfterCommit.
	// One gitiles log call returns at most 10000 commits.
	// It is unlikely that (pagesize + offset) will be greater than 10000, we just throw NotFound here if that happens.
	requiredNumCommits := pageSize + offset
	if requiredNumCommits > 10000 {
		return nil, appstatus.Errorf(codes.NotFound, "cannot find source positions because test verdicts is too sparse")
	}
	ref := commitsWithVerdicts[0].Ref
	gitilesClient, err := gitiles.NewClient(ctx, ref.Gitiles.Host.String())
	if err != nil {
		return nil, errors.Annotate(err, "create gitiles client").Err()
	}
	logReq := &gitilespb.LogRequest{
		Project:    ref.Gitiles.Project.String(),
		Committish: closestAfterCommitHash,
		PageSize:   int32(requiredNumCommits),
		TreeDiff:   true,
	}
	logRes, err := gitilesClient.Log(ctx, logReq)
	if err != nil {
		return nil, errors.Annotate(err, "gitiles log").Err()
	}
	// The response from gitiles contains commits from closestAfterCommit.
	// Commit at the requested start position is at offset.
	logs := logRes.Log[offset:]
	res := []*pb.SourcePositionsVerdicts{}
	for i, commit := range logs {
		pos := startPosition - int64(i)
		commitWithVerdicts := commitWithVerdictsAtSourcePosition(commitsWithVerdicts, pos)
		tvspb := []*pb.TestVerdict{}
		if commitWithVerdicts != nil {
			tvspb = toVerdictsProto(commitWithVerdicts.TestVerdicts)
		}
		cwv := &pb.SourcePositionsVerdicts{
			Commit:   commit,
			Position: pos,
			Verdicts: tvspb,
		}
		res = append(res, cwv)
	}
	// Page token contains the source position where next page should start from.
	nextPageToken := pagination.Token(fmt.Sprintf("%d", startPosition-pageSize))
	return &pb.QuerySourcePositionsVerdictsResponse{
		SourcePositionsVerdicts: res,
		NextPageToken:           nextPageToken,
	}, nil
}

func toVerdictsProto(bqVerdicts []*testverdicts.TestVerdict) []*pb.TestVerdict {
	res := make([]*pb.TestVerdict, 0, len(bqVerdicts))
	for _, tv := range bqVerdicts {
		if !tv.HasAccess {
			// The caller doesn't have access to this test verdict.
			continue
		}
		tvpb := &pb.TestVerdict{
			TestId:        tv.TestID,
			VariantHash:   tv.VariantHash,
			InvocationId:  tv.InvocationID,
			Status:        pb.TestVerdictStatus(pb.TestVerdictStatus_value[tv.Status]),
			PartitionTime: timestamppb.New(tv.PartitionTime),
			Changelists:   []*pb.Changelist{},
		}
		if tv.PassedAvgDurationUsec.Valid {
			tvpb.PassedAvgDuration = durationpb.New(time.Duration(int(tv.PassedAvgDurationUsec.Float64*1000)) * time.Millisecond)
		}
		for _, cl := range tv.Changelists {
			tvpb.Changelists = append(tvpb.Changelists, &pb.Changelist{
				Host:      cl.Host.String(),
				Change:    cl.Change.Int64,
				Patchset:  int32(cl.Patchset.Int64),
				OwnerKind: pb.ChangelistOwnerKind(pb.ChangelistOwnerKind_value[cl.OwnerKind.String()]),
			})
		}
		res = append(res, tvpb)
	}
	return res
}

// commitWithVerdictsAtSourcePosition find the testverdicts.CommitWithVerdicts at a certain source position.
// It returns nil if not found.
func commitWithVerdictsAtSourcePosition(commits []*testverdicts.CommitWithVerdicts, sourcePosition int64) *testverdicts.CommitWithVerdicts {
	for _, commit := range commits {
		if sourcePosition == commit.Position {
			return commit
		}
	}
	return nil
}

// closestAfterCommit returns the commit hash belongs to the commit in rows which is closest (or equal) to commit at pos and after pos.
// This function assumes rows are sorted by source position ASC.
func closestAfterCommit(pos int64, rows []*testverdicts.CommitWithVerdicts) (commitHash string, offset int64, exist bool) {
	for _, r := range rows {
		if r.Position >= pos {
			return r.CommitHash, r.Position - pos, true
		}
	}
	return "", 0, false
}

func parseQuerySourcePositionsVerdictsPageToken(pageToken string) (int64, error) {
	tokens, err := pagination.ParseToken(pageToken)
	if err != nil {
		return 0, invalidArgumentError(err)
	}
	if len(tokens) != 1 {
		return 0, invalidArgumentError(err)
	}
	pos, err := strconv.Atoi(tokens[0])
	if err != nil {
		return 0, invalidArgumentError(err)
	}
	return int64(pos), nil
}

func validateQuerySourcePositionsVerdictsRequest(req *pb.QuerySourcePositionsVerdictsRequest) error {
	if err := pbutil.ValidateProject(req.Project); err != nil {
		return errors.Annotate(err, "project").Err()
	}
	if err := rdbpbutil.ValidateTestID(req.TestId); err != nil {
		return errors.Annotate(err, "test_id").Err()
	}
	if err := ValidateVariantHash(req.VariantHash); err != nil {
		return errors.Annotate(err, "variant_hash").Err()
	}
	if err := ValidateRefHash(req.RefHash); err != nil {
		return errors.Annotate(err, "ref_hash").Err()
	}
	if err := pagination.ValidatePageSize(req.GetPageSize()); err != nil {
		return errors.Annotate(err, "page_size").Err()
	}
	if req.StartSourcePosition <= 0 {
		return errors.Reason("start_source_position: must be a positive number").Err()
	}
	return nil
}
