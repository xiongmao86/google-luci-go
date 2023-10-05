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
	"testing"

	. "go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/assertimpl"
	"go.chromium.org/luci/common/testing/assert/should"
)

func TestBeNil(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, nil, should.BeNil)
	ftb.MustPass()

	Assert(ftb, []string(nil), should.BeNil)
	ftb.MustPass()

	Assert(ftb, (*struct{})(nil), should.BeNil)
	ftb.MustPass()

	Assert(ftb, "", should.BeNil)
	ftb.MustFailWithLines("should.BeNil", "cannot be checked for nil")
	ftb.Reset()

	Assert(ftb, []string{"yo"}, should.BeNil)
	ftb.MustFailWithLines("should.BeNil", `Actual: []string{"yo"}`)
	ftb.Reset()
}

func TestNotBeNil(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, []string{"yo"}, should.NotBeNil)
	ftb.MustPass()

	Assert(ftb, &struct{}{}, should.NotBeNil)
	ftb.MustPass()

	Assert(ftb, nil, should.NotBeNil)
	ftb.MustFailWithLines("should.NotBeNil")
	ftb.Reset()

	Assert(ftb, []string(nil), should.NotBeNil)
	ftb.MustFailWithLines("should.NotBeNil")
	ftb.Reset()

	Assert(ftb, (*struct{})(nil), should.NotBeNil)
	ftb.MustFailWithLines("should.NotBeNil")
	ftb.Reset()
}

func TestBeZero(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, nil, should.BeZero)
	ftb.MustPass()

	Assert(ftb, []string(nil), should.BeZero)
	ftb.MustPass()

	Assert(ftb, (*struct{})(nil), should.BeZero)
	ftb.MustPass()

	Assert(ftb, "", should.BeZero)
	ftb.MustPass()

	Assert(ftb, 0, should.BeZero)
	ftb.MustPass()

	Assert(ftb, []string{"yo"}, should.BeZero)
	ftb.MustFailWithLines("should.BeZero", `Actual: []string{"yo"}`)
	ftb.Reset()
}

func TestNotBeZero(t *testing.T) {
	ftb := assertimpl.NewFakeTB(t)

	Assert(ftb, "hi", should.NotBeZero)
	ftb.MustPass()

	Assert(ftb, 100, should.NotBeZero)
	ftb.MustPass()

	Assert(ftb, nil, should.NotBeZero)
	ftb.MustFailWithLines("should.NotBeZero[nil]")
	ftb.Reset()

	Assert(ftb, "", should.NotBeZero)
	ftb.MustFailWithLines("should.NotBeZero[string]")
	ftb.Reset()
}
