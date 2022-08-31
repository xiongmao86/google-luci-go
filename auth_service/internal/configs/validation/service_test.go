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

package validation

import (
	"context"
	"strings"
	"testing"

	"go.chromium.org/luci/config/validation"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)


func TestAllowlistConfigValidation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	Convey("Validate Config", t, func() {
		vctx := &validation.Context{Context: ctx}
		configSet := "services/chrome-infra-auth-dev"
		path := "ip_allowlist.cfg"

		Convey("Loading bad proto", func() {
			content := []byte(` bad: "config" `)
			So(validateAllowlist(vctx, configSet, path, content), ShouldBeNil)
			So(vctx.Finalize().Error(), ShouldContainSubstring, "unknown field")
		})

		const okCfg = `
		# Realistic config.
			ip_allowlists {
				name: "bots"
				includes: "region99"
				subnets: "108.177.31.12"
			}

			ip_allowlists {
				name: "chromium-test-dev-bots"
				includes: "bots"
			}

			ip_allowlists {
				name: "region99"
				subnets: "127.0.0.1/20"
			}
		`

		Convey("OK", func() {
			Convey("fully loaded", func() {
				So(validateAllowlist(vctx, configSet, path, []byte(okCfg)), ShouldBeNil)
				So(vctx.Finalize(), ShouldBeNil)
			})
			Convey("empty", func() {
				So(validateAllowlist(vctx, configSet, path, []byte{}), ShouldBeNil)
				So(vctx.Finalize(), ShouldBeNil)
			})
		})

		Convey("Catches regexp bugs", func() {
			badCfg := strings.Replace(okCfg, `name: "chromium-test-dev-bots"`, `name: "?!chrome-test-dev-bots)"`, 1)
			So(validateAllowlist(vctx, configSet, path, []byte(badCfg)), ShouldBeNil)
			So(vctx.Finalize().Error(), ShouldContainSubstring, "invalid ip allowlist name")
		})

		Convey("Catches duplicate allowlist bug", func(){
			badCfg := `
				ip_allowlists {
					name: "bots"
				}

				ip_allowlists {
					name: "chromium-test-dev-bots"
					includes: "bots"
				}

				ip_allowlists {
					name: "bots"
				}
			`
			So(validateAllowlist(vctx, configSet, path, []byte(badCfg)), ShouldBeNil)
			So(vctx.Finalize().Error(), ShouldContainSubstring, "ip allowlist is defined twice")
		})

		Convey("Bad CIDR format", func() {
			badCfg := `
				ip_allowlists {
					name: "bots"
					subnets: "not a subnet/"
				}
			`
			So(validateAllowlist(vctx, configSet, path, []byte(badCfg)), ShouldBeNil)
			So(vctx.Finalize().Error(), ShouldContainSubstring, "invalid CIDR address")
		})

		Convey("Bad standard IP format", func() {
			badCfg := `
				ip_allowlists {
					name: "bots"
					subnets: "not a subnet"
				}
			`
			So(validateAllowlist(vctx, configSet, path, []byte(badCfg)), ShouldBeNil)
			So(vctx.Finalize().Error(), ShouldContainSubstring, "unable to parse ip for subnet")
		})

		Convey("Multiple subnet errors in one vctx", func() {
			badCfg := `
				ip_allowlists {
					name: "bots"
					subnets: "not a subnet/"
					subnets: "not a subnet"
				}
			`
			So(validateAllowlist(vctx, configSet, path, []byte(badCfg)), ShouldBeNil)
			errs := vctx.Finalize().(*validation.Error).Errors
			So(len(errs), ShouldEqual, 2)
		})

		Convey("Bad Identity format", func() {
			badCfg := `
			assignments {
				identity: "cjacomet@google.com"
				ip_allowlist_name: "bots"
			}
		`
		So(validateAllowlist(vctx, configSet, path, []byte(badCfg)), ShouldBeNil)
		So(vctx.Finalize().Error(), ShouldContainSubstring, "bad identity")
		})

		Convey("Unknown allowlist in assignment", func() {
			badCfg := `
			assignments {
				identity: "user:cjacomet@google.com"
				ip_allowlist_name: "bots"
			}
		`
		So(validateAllowlist(vctx, configSet, path, []byte(badCfg)), ShouldBeNil)
		So(vctx.Finalize().Error(), ShouldContainSubstring, "unknown allowlist")
		})

		Convey("Identity defined twice", func() {
			badCfg := `
				ip_allowlists {
					name: "bots"
				}
				assignments {
					identity: "user:cjacomet@google.com"
					ip_allowlist_name: "bots"
				}
				assignments {
					identity: "user:cjacomet@google.com"
					ip_allowlist_name: "bots"
				}
			`
			So(validateAllowlist(vctx, configSet, path, []byte(badCfg)), ShouldBeNil)
			So(vctx.Finalize().Error(), ShouldContainSubstring, "defined twice")
		})

		Convey("Validate allowlist unknown includes", func() {
			badCfg := `
				ip_allowlists {
					name: "bots"
					subnets: []
					includes: ["unknown"]
				}
			`
			So(validateAllowlist(vctx, configSet, path, []byte(badCfg)), ShouldBeNil)
			So(vctx.Finalize(), ShouldErrLike, "contains unknown allowlist")
		})

		Convey("Validate allowlist", func() {})
	})
}