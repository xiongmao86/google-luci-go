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

package tryjob

import (
	"slices"
	"testing"
	"time"

	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/comparison"
	"go.chromium.org/luci/common/testing/truth/should"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/cvtesting"
)

func TestQueryTryjobIDsUpdatedBefore(t *testing.T) {
	t.Parallel()
	ct := cvtesting.Test{}
	ctx := ct.SetUp(t)

	nextBuildID := int64(1)
	createNTryjobs := func(n int) []*Tryjob {
		tryjobs := make([]*Tryjob, n)
		for i := range tryjobs {
			eid := MustBuildbucketID("example.com", nextBuildID)
			nextBuildID++
			tryjobs[i] = eid.MustCreateIfNotExists(ctx)
		}
		return tryjobs
	}

	var allTryjobs []*Tryjob
	allTryjobs = append(allTryjobs, createNTryjobs(1000)...)
	ct.Clock.Add(1 * time.Minute)
	allTryjobs = append(allTryjobs, createNTryjobs(1000)...)
	ct.Clock.Add(1 * time.Minute)
	allTryjobs = append(allTryjobs, createNTryjobs(1000)...)

	before := ct.Clock.Now().Add(-30 * time.Second)
	var expected common.TryjobIDs
	for _, tj := range allTryjobs {
		if tj.EntityUpdateTime.Before(before) {
			expected = append(expected, tj.ID)
		}
	}
	slices.Sort(expected)

	actual, err := QueryTryjobIDsUpdatedBefore(ctx, before)
	assert.NoErr(t, err)
	assert.Loosely(t, actual, should.Match(expected))
}

func TestIsTryjobEnded(t *testing.T) {
	t.Parallel()

	expected := []struct {
		status Status
		ret    comparison.Func[bool]
	}{
		{status: Status_STATUS_UNSPECIFIED, ret: should.BeFalse},
		{status: Status_PENDING, ret: should.BeFalse},
		{status: Status_TRIGGERED, ret: should.BeFalse},
		{status: Status_ENDED, ret: should.BeTrue},
		{status: Status_CANCELLED, ret: should.BeTrue},
		{status: Status_UNTRIGGERED, ret: should.BeTrue},
	}

	ftt.Run("IsTryjobEnded works", t, func(t *ftt.Test) {
		for _, exp := range expected {
			assert.That(t, IsTryjobEnded(exp.status), exp.ret)
		}
	})

	ftt.Run("This test is aware of all the statuses", t, func(t *ftt.Test) {
		for _, exp := range expected {
			delete(Status_name, int32(exp.status))
		}
		assert.That(t, len(Status_name), should.Equal(0))
	})
}
