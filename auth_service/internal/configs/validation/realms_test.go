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

package validation

import (
	"context"
	"fmt"
	"testing"

	"go.chromium.org/luci/auth_service/constants"
	"go.chromium.org/luci/auth_service/testsupport"
	realmsconf "go.chromium.org/luci/common/proto/realms"
	"go.chromium.org/luci/config/validation"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestServiceRealmsCfgValidation(t *testing.T) {
	t.Parallel()

	Convey("Service realms config validation", t, func() {
		vCtx := &validation.Context{Context: context.Background()}
		configSet := "services/test-app-id"
		path := "realms.cfg"

		Convey("loading bad proto", func() {
			content := []byte(`bad: "config"`)
			So(validateServiceRealmsCfg(vCtx, configSet, path, content), ShouldBeNil)
			So(vCtx.Finalize(), ShouldNotBeNil)
		})
	})
}

func TestRealmsValidator(t *testing.T) {
	t.Parallel()

	Convey("Common realms config validation", t, func() {
		vCtx := &validation.Context{Context: context.Background()}
		validator := &realmsValidator{
			db:            testsupport.PermissionsDB(true),
			allowInternal: false,
		}

		Convey("empty config is valid", func() {
			testCfg := &realmsconf.RealmsCfg{}
			validator.Validate(vCtx, testCfg)
			So(vCtx.Finalize(), ShouldBeNil)
		})

		Convey("custom role must have correct prefix", func() {
			testCfg := &realmsconf.RealmsCfg{
				CustomRoles: []*realmsconf.CustomRole{
					{Name: "role/notCustom"},
				},
			}
			validator.Validate(vCtx, testCfg)
			So(vCtx.Finalize(), ShouldErrLike,
				fmt.Sprintf("role name should have prefix %q", constants.PrefixCustomRole))
		})

		Convey("duplicate custom role", func() {
			testCfg := &realmsconf.RealmsCfg{
				CustomRoles: []*realmsconf.CustomRole{
					{Name: "customRole/tester"},
					{Name: "customRole/tester"},
				},
			}
			validator.Validate(vCtx, testCfg)
			So(vCtx.Finalize(), ShouldErrLike, "custom role already defined")
		})

		Convey("custom role references unknown permission", func() {
			testCfg := &realmsconf.RealmsCfg{
				CustomRoles: []*realmsconf.CustomRole{
					{Name: "customRole/tester", Permissions: []string{"luci.dev.test"}},
				},
			}
			validator.Validate(vCtx, testCfg)
			So(vCtx.Finalize(), ShouldErrLike, "not defined in permissions DB")

		})

	})
}
