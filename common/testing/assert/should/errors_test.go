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

package should_test

import (
	"errors"
	"fmt"
	"testing"

	. "go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/assertimpl"
	"go.chromium.org/luci/common/testing/assert/should"
)

func TestErrLike(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	var err error
	Assert(ftb, err, should.ErrLike(nil))
	ftb.MustPass()

	err = errors.New("something")
	Assert(ftb, err, should.ErrLike("thing"))
	ftb.MustPass()

	Assert(ftb, err, should.ErrLike(err))
	ftb.MustPass()

	Assert(ftb, fmt.Errorf("derived: %w", err), should.ErrLike(err))
	ftb.MustPass()

	Assert(ftb, err, should.ErrLike(nil))
	ftb.MustFailWithLines("should.ErrLike", "non-nil")
	ftb.Reset()

	Assert(ftb, err, should.ErrLike("wow"))
	ftb.MustFailWithLines("should.ErrLike", "missing substring")
	ftb.Reset()

	// different error
	Assert(ftb, err, should.ErrLike(errors.New("something")))
	ftb.MustFailWithLines("should.ErrLike", "does not contain the expected error")
	ftb.Reset()

	mustErrPanicLike(t, "should.ErrLike: got `int`", func() {
		should.ErrLike(100)
	})
}
