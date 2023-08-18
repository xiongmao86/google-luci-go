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

package assert

import (
	"testing"

	"go.chromium.org/luci/common/testing/assert/assertimpl"
)

func TestAssertFail(t *testing.T) {
	ftb := assertimpl.FakeTB{T: t}

	Assert(&ftb, 102, func(actual any) *assertimpl.Result {
		if actual != 100 {
			return assertimpl.NewResult("should.Be100")
		}
		return nil
	})

	ftb.MustFailWithLines("should.Be100 FAILED")
}

func TestAssertPass(t *testing.T) {
	ftb := assertimpl.FakeTB{T: t}

	Assert(&ftb, 100, func(actual any) *assertimpl.Result {
		if actual != 100 {
			return assertimpl.NewResult("should.Be100")
		}
		return nil
	})
	ftb.MustPass()
}

func TestAssertBadType(t *testing.T) {
	ftb := assertimpl.FakeTB{T: t}

	Assert(&ftb, 100, func(actual string) *assertimpl.Result {
		if actual != "hello" {
			return assertimpl.NewResult("should.BeHello")
		}
		return nil
	})

	ftb.MustBeWrongType("int", "string")
}
