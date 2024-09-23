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

package changepoints

import (
	"context"
	"fmt"
	"testing"
	"time"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"

	"go.chromium.org/luci/analysis/internal/pagination"
)

func TestParseReadChangepointGroupSummariesPageToken(t *testing.T) {
	ftt.Run(`Test parseReadChangepointGroupSummariesPageToken`, t, func(t *ftt.Test) {
		ctx := context.Background()
		now := time.Date(2024, time.September, 23, 0, 0, 0, 0, time.UTC)
		ctx, _ = testclock.UseTime(ctx, now)

		t.Run(`valid token`, func(t *ftt.Test) {
			maxVersion := now
			nextPageToken := pagination.Token(fmt.Sprint(maxVersion.Unix()), "123", "testid", "variantHash", "refhash", "100")

			maxVersionUnix, afterStartHourUnix, afterTestID, afterVariantHash, afterRefHash, afterNominalStartPosition, err := parseReadChangepointGroupSummariesPageToken(ctx, nextPageToken)
			assert.That(t, err, should.ErrLike(nil))
			assert.That(t, maxVersionUnix, should.Equal(int(maxVersion.Unix())))
			assert.That(t, afterStartHourUnix, should.Equal(123))
			assert.That(t, afterTestID, should.Equal("testid"))
			assert.That(t, afterVariantHash, should.Equal("variantHash"))
			assert.That(t, afterRefHash, should.Equal("refhash"))
			assert.That(t, afterNominalStartPosition, should.Equal(100))
		})

		t.Run(`expired token`, func(t *ftt.Test) {
			maxVersion := now.Add(-50 * time.Minute)
			nextPageToken := pagination.Token(fmt.Sprint(maxVersion.Unix()), "123", "testid", "variantHash", "refhash", "100")

			_, _, _, _, _, _, err := parseReadChangepointGroupSummariesPageToken(ctx, nextPageToken)
			assert.That(t, err, should.ErrLike("page token has expired"))
		})

		t.Run(`malformated token`, func(t *ftt.Test) {
			nextPageToken := pagination.Token("one", "123", "testid", "variantHash", "refhash", "100")

			_, _, _, _, _, _, err := parseReadChangepointGroupSummariesPageToken(ctx, nextPageToken)
			assert.That(t, err, should.ErrLike("expect the first page_token component to be an integer"))
		})
	})
}
