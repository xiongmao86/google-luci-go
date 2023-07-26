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

package resultdb

import (
	"context"
	"time"

	"cloud.google.com/go/spanner"

	"go.chromium.org/luci/grpc/grpcutil"
	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/appstatus"

	"go.chromium.org/luci/resultdb/internal/baselines"
	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/invocations/graph"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/resultdb/rdbperms"

	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/realms"
	"go.chromium.org/luci/server/span"
)

const noPermissionsError = "Caller does not have permission to query new test variants"

// validateQueryNewTestVariantsRequest ensures that:
//  1. Arguments are valid
//  2. The caller has permission.
//  3. The baseline is ready for use. A baseline is not ready state if the
//     baseline identifier is in the Baseline table and lastUpdated is within 72 hours.
func validateQueryNewTestVariantsRequest(ctx context.Context, req *pb.QueryNewTestVariantsRequest) (bool, error) {
	// Invocation and BaselineID provided must be formatted correctly.
	invID, err := pbutil.ParseInvocationName(req.Invocation)
	if err != nil {
		return false, appstatus.Error(codes.InvalidArgument, errors.Annotate(err, "invocation").Err().Error())
	}
	inv := invocations.ID(invID)

	if err = pbutil.ValidateBaselineID(req.BaselineId); err != nil {
		return false, appstatus.Error(codes.InvalidArgument, errors.Annotate(err, "baseline_id").Err().Error())
	}

	rCtx, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	// Read the realm of the invocation so that we can check permissions by
	// building realm <project>:@project.
	r, err := invocations.ReadRealm(rCtx, inv)
	if err != nil {
		// If the invocation does not exist, we mask the error with permission
		// denied to avoid leaking resource existence.
		if grpcutil.Code(err) == codes.NotFound {
			return false, appstatus.Errorf(codes.PermissionDenied, noPermissionsError)
		} else {
			return false, err
		}
	}

	project, _ := realms.Split(r)
	realm := realms.Join(project, realms.ProjectRealm)
	if err := realms.ValidateRealmName(realm, realms.GlobalScope); err != nil {
		return false, errors.Annotate(err, "realm").Err()
	}

	// Caller must have "resultdb.baselines.get".
	switch allowed, err := auth.HasPermission(ctx, rdbperms.PermGetBaseline, r, nil); {
	case err != nil:
		return false, err
	case !allowed:
		return false, appstatus.Error(codes.PermissionDenied, noPermissionsError)
	}

	// If the baseline identifier is in the Baselines table, ensure that lastUpdated
	// is older than 72 hours.
	baseline, err := baselines.Read(rCtx, project, req.BaselineId)
	if err != nil {
		// If the baseline is not found, it could've been ejected from the Baseline table
		// meaning that it hasn't been marked for submission in a while and should not be
		// used for new test calculation.
		if err == baselines.NotFound {
			return false, nil
		} else {
			return false, err
		}
	}
	if time.Now().UTC().Sub(baseline.CreationTime).Hours() <= 72 {
		return false, nil
	}

	return true, nil
}

// findNewTests calculates the difference between test variants for the baseline and test variants from
// the invocation in the request.
func findNewTests(ctx context.Context, baselineID string, allInvs []string) ([]*pb.NewTestVariant, error) {
	ctx, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	if len(allInvs) == 0 {
		return nil, nil
	}

	st := spanner.NewStatement(`
		SELECT DISTINCT
			tr.TestId,
			tr.VariantHash,
		FROM (
			SELECT
				TestId,
				VariantHash,
			FROM TestResults
			WHERE InvocationId IN UNNEST(@allInvs)
		) tr
		LEFT JOIN (
			SELECT
				TestId,
				VariantHash,
			FROM BaselineTestVariants b
			WHERE BaselineId = @baselineID
		) b
		ON b.TestId = tr.TestID AND b.VariantHash = tr.VariantHash
		WHERE b.TestId IS NULL
		ORDER BY tr.TestId
	`)

	st.Params = spanutil.ToSpannerMap(map[string]any{
		"baselineID": baselineID,
		"allInvs":    allInvs,
	})
	it := span.Query(ctx, st)

	res := []*pb.NewTestVariant{}
	err := it.Do(func(r *spanner.Row) error {
		var testID, variantHash string
		err := r.Columns(&testID, &variantHash)

		if err != nil {
			return errors.Annotate(err, "read new test variant row").Err()
		}

		tv := &pb.NewTestVariant{
			TestId:      testID,
			VariantHash: variantHash,
		}
		res = append(res, tv)
		return nil
	})

	return res, err
}

// findAllInvocations searches for all included invocations.
func findAllInvocations(ctx context.Context, invIDs invocations.IDSet) ([]string, error) {
	ctx, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	invs, err := graph.Reachable(ctx, invIDs)
	if err != nil {
		return nil, err
	}
	rInvs := make([]string, 0)
	for invID, inv := range invs.Invocations {
		if !inv.HasTestResults {
			continue
		}
		rInvs = append(rInvs, invID.RowID())
	}
	return rInvs, nil
}

// QueryNewTestVariants implements pb.ResultDBServer.
func (s *resultDBServer) QueryNewTestVariants(ctx context.Context, req *pb.QueryNewTestVariantsRequest) (*pb.QueryNewTestVariantsResponse, error) {
	isReady, err := validateQueryNewTestVariantsRequest(ctx, req)
	if err != nil {
		return nil, errors.Annotate(err, "new test variants").Err()
	}
	if !isReady {
		return &pb.QueryNewTestVariantsResponse{
			IsBaselineReady: false,
		}, nil
	}

	// the response from graph.Reachable() should also include the invocation being
	// passed to it.
	reqInv := invocations.MustParseName(req.Invocation)
	rInvs, err := findAllInvocations(ctx, invocations.NewIDSet(reqInv))
	if err != nil {
		return nil, errors.Annotate(err, "failed to read the reach").Err()
	}

	nt, err := findNewTests(ctx, req.BaselineId, rInvs)
	if err != nil {
		return nil, errors.Annotate(err, "failed to query for new tests").Err()
	}

	return &pb.QueryNewTestVariantsResponse{
		NewTests:        nt,
		IsBaselineReady: is_ready,
	}, nil
}
