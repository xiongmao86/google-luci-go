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

package acls

import (
	"fmt"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/cv/internal/cvtesting"
)

func TestMembership(t *testing.T) {
	t.Parallel()

	Convey("Membership", t, func() {
		ct := cvtesting.Test{}
		ctx, cancel := ct.SetUp(t)
		defer cancel()

		makeIdentity := func(email string) identity.Identity {
			id, err := identity.MakeIdentity(fmt.Sprintf("%s:%s", identity.User, email))
			So(err, ShouldBeNil)
			return id
		}

		const linkedEmail1 = "foo@google.com"
		const linkedEmail2 = "foo@chromium.org"
		groups := []string{"nooglers", "googlers", "xooglers"}
		ct.AddMember(linkedEmail1, "googlers")
		ct.GFake.AddLinkedAccountMapping([]string{linkedEmail1, linkedEmail2})

		Convey("IsGerritMember returns true when the given identity is authorized", func() {
			ok, err := IsGerritMember(ctx, ct.GFake, "foo", "bar", makeIdentity(linkedEmail1), groups)
			So(err, ShouldBeNil)
			So(ok, ShouldBeTrue)
		})

		Convey("IsGerritMember returns true when the given identity's linked account is authorized", func() {
			ok, err := IsGerritMember(ctx, ct.GFake, "foo", "bar", makeIdentity(linkedEmail2), groups)
			So(err, ShouldBeNil)
			So(ok, ShouldBeTrue)
		})
	})
}
