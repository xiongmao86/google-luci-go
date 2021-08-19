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

package resultdb

import (
	"context"
	"fmt"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/span"
	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/permissions"
	"go.chromium.org/luci/resultdb/internal/testvariants"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
)

// BatchGetTestVariants implements the RPC method of the same name.
func (s *resultDBServer) BatchGetTestVariants(ctx context.Context, in *pb.BatchGetTestVariantsRequest) (*pb.BatchGetTestVariantsResponse, error) {
	if err := permissions.VerifyInvNames(ctx, permListTestResults, in.Invocation); err != nil {
		return nil, err
	}

	if len(in.TestVariants) > 500 {
		return nil, appstatus.Errorf(codes.InvalidArgument, "a maximum of 500 test variants can be requested at once")
	}

	invId, err := pbutil.ParseInvocationName(in.Invocation)
	if err != nil {
		return nil, errors.Annotate(err, "invocation: %q", in.Invocation).Err()
	}

	// TODO: Should we validate test id and variant hash for each request? And
	// if so, is this an overall error or do we just skip that request?
	//for _, variantId := range in.TestVariants {
	//	if err := ValidateTestId(variantId.TestId); err != nil {
	//		return errors.Annotate(err, "test_id: %q", variantId.TestId)
	//	}
	//}

	// Open a transaction.
	ctx, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	invs, err := invocations.Reachable(ctx, invocations.NewIDSet(invocations.ID(invId)))
	if err != nil {
		return nil, errors.Annotate(err, "failed to fetch invocations").Err()
	}

	// TODO: How to execute the query? TestResults table contains each of
	// InvocationId, TestId, VariantHash, and here we have a list of
	// (TestId, VariantHash) pairs, and a list of InvocationId's. We don't know
	// which invocations will have which test variants, so we can't just query
	// them directly unless we take the product of the two lists which would
	// have quite bad worst-case performance.
	//
	// Possible approaches:
	// * Query (InvocationId, TestId, VariantHash), for every combination of
	//   InvocationId and (TestId, VariantHash)
	// * Query InvocationId for all invocations, and then scan the results for
	//   those matching one of our given (TestId, VariantHash) pairs
	// What does query do?

	// Query test variants with an empty predicate, which should match
	// everything.
	q := testvariants.Query{
		InvocationIDs: invs,
		Predicate:     &pb.TestVariantPredicate{},
		PageSize:      500, // TODO: This isn't correct.
		PageToken:     "",
	}

	var allTvs []*pb.TestVariant
	if allTvs, _, err = q.Fetch(ctx); err != nil {
		return nil, errors.Annotate(err, "failed to read test variants").Err()
	}

	variantIds := stringset.New(len(in.TestVariants))
	for _, tvId := range in.TestVariants {
		variantIds.Add(fmt.Sprintf("%s/%s", tvId.TestId, tvId.VariantHash))
	}

	var tvs []*pb.TestVariant
	for _, tv := range allTvs {
		// Could alternatively implement this by sorting the input requests and
		// exploit the ordering of the return value of Query, stepping through
		// both in parallel.
		if variantIds.Has(fmt.Sprintf("%s/%s", tv.TestId, tv.VariantHash)) {
			tvs = append(tvs, tv)
		}
	}

	return &pb.BatchGetTestVariantsResponse{TestVariants: tvs}, nil
}
