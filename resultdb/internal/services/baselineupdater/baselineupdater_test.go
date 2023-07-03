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

package baselineupdater

import (
	"fmt"
	"testing"

	"cloud.google.com/go/spanner"
	. "github.com/smartystreets/goconvey/convey"

	. "go.chromium.org/luci/common/testing/assertions"

	"go.chromium.org/luci/resultdb/internal/baselines"
	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/internal/testutil/insert"

	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/span"
)

func TestShouldMarkSubmitted(t *testing.T) {
	Convey(`ShouldMarkSubmitted`, t, func() {
		ctx := testutil.SpannerTestContext(t)

		Convey(`FinalizedInvocation`, func() {
			testutil.MustApply(ctx, testutil.CombineMutations(
				insert.InvocationWithInclusions("a", pb.Invocation_FINALIZED, nil),
			)...)

			inv, err := shouldMarkSubmitted(ctx, "a")
			So(err, ShouldBeNil)
			So(inv.Name, ShouldEqual, "invocations/a")
		})

		Convey(`Not Finalized Invocation`, func() {
			testutil.MustApply(ctx, testutil.CombineMutations(
				insert.InvocationWithInclusions("a", pb.Invocation_ACTIVE, nil),
			)...)

			_, err := shouldMarkSubmitted(ctx, "a")
			So(err, ShouldErrLike, `the invocation is not yet finalized`)
		})

		Convey(`Non existent invocation`, func() {
			testutil.MustApply(ctx, testutil.CombineMutations(
				insert.InvocationWithInclusions("a", pb.Invocation_FINALIZED, nil),
			)...)

			_, err := shouldMarkSubmitted(ctx, "random")
			So(err, ShouldErrLike, `invocations/random not found`)
		})
	})
}

func TestTryMarkInvocationSubmitted(t *testing.T) {
	Convey(`e2e`, t, func() {
		ctx := testutil.SpannerTestContext(t)

		testutil.MustApply(ctx, testutil.CombineMutations(
			insert.InvocationWithInclusions("inv1", pb.Invocation_FINALIZED, map[string]any{"BaselineId": "try:linux-rel"}, "inv2"),
			insert.InvocationWithInclusions("inv2", pb.Invocation_FINALIZED, map[string]any{"BaselineId": "try:linux-rel"}),
		)...)

		// Split the test results between parent and included to ensure that the query
		// fetches results for all included invs.
		ms := make([]*spanner.Mutation, 0)
		for i := 1; i <= 4000; i++ {
			ms = append(ms, insert.TestResults("inv1", fmt.Sprintf("testId%d", i), pbutil.Variant("a", "b"), pb.TestStatus_PASS)...)
		}
		for i := 4001; i <= 8001; i++ {
			ms = append(ms, insert.TestResults("inv2", fmt.Sprintf("testId%d", i), pbutil.Variant("a", "b"), pb.TestStatus_PASS)...)
		}

		testutil.MustApply(ctx, testutil.CombineMutations(ms)...)
		err := tryMarkInvocationSubmitted(ctx, invocations.ID("inv1"))
		So(err, ShouldBeNil)

		var (
			project     string
			baselineID  string
			testID      string
			variantHash string
		)

		// fetch the 8001 entry to ensure that test results that exceed the
		// 8000 limit and are also nested as subinvocations are being processed
		key := spanner.Key{"testproject", "try:linux-rel", "testId8001", pbutil.VariantHash(pbutil.Variant("a", "b"))}
		testutil.MustReadRow(ctx, "BaselineTestVariants", key, map[string]any{
			"Project":     &project,
			"BaselineId":  &baselineID,
			"TestId":      &testID,
			"VariantHash": &variantHash,
		})
		So(project, ShouldEqual, "testproject")
		So(baselineID, ShouldEqual, "try:linux-rel")
		So(testID, ShouldEqual, "testId8001")

		// find the baseline in the baselines table
		ctx, cancel := span.ReadOnlyTransaction(ctx)
		defer cancel()
		baseline, err := baselines.Read(ctx, "testproject", "try:linux-rel")
		So(err, ShouldBeNil)
		So(project, ShouldEqual, baseline.Project)
		So(baselineID, ShouldEqual, baseline.BaselineID)
	})
}
