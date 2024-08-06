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

package config

import (
	"context"
	"testing"

	"go.chromium.org/luci/config/validation"

	configpb "go.chromium.org/luci/source_index/proto/config"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

const project = "fakeproject"
const chromiumMilestoneProject = "chrome-m101"

func TestValidateConfig(t *testing.T) {
	t.Parallel()

	validateCfg := func(cfg *configpb.Config) error {
		c := validation.Context{Context: context.Background()}
		validateConfig(&c, cfg)
		return c.Finalize()
	}

	Convey("validate regex", t, func() {
		Convey("accept valid config", func() {
			cfg := &configpb.Config{
				Hosts: []*configpb.Config_Host{
					{
						Host: "chromium.googlesource.com",
						Repositories: []*configpb.Config_Host_Repository{
							{
								Name:              "repo1",
								IncludeRefRegexes: []string{"^main$"},
							},
							{
								Name:              "repo2",
								IncludeRefRegexes: []string{"^main2$"},
							},
						},
					},
					{
						Host: "another-host.googlesource.com",
						Repositories: []*configpb.Config_Host_Repository{
							{
								Name:              "valid/repo",
								IncludeRefRegexes: []string{"^main$"},
							},
							{
								Name:              "another-repo2",
								IncludeRefRegexes: []string{"^main2$"},
							},
						},
					},
				},
			}
			So(validateCfg(cfg), ShouldBeNil)
		})

		Convey("reject invalid gitiles host", func() {
			cfg := &configpb.Config{
				Hosts: []*configpb.Config_Host{
					{
						Host: "chromium.googlesource.com",
						Repositories: []*configpb.Config_Host_Repository{
							{
								Name:              "repo1",
								IncludeRefRegexes: []string{"^main$"},
							},
						},
					},
					{
						Host: "chromium.not-googlesource.com",
						Repositories: []*configpb.Config_Host_Repository{
							{
								Name:              "repo",
								IncludeRefRegexes: []string{"^main$"},
							},
						}},
				},
			}
			So(validateCfg(cfg), ShouldErrLike, "hosts #1 / host", "is not a valid Gitiles host")
		})

		Convey("reject invalid repo", func() {
			cfg := &configpb.Config{
				Hosts: []*configpb.Config_Host{
					{
						Host: "chromium.googlesource.com",
						Repositories: []*configpb.Config_Host_Repository{
							{
								Name:              "valid/repo",
								IncludeRefRegexes: []string{"^main$"},
							},
							{
								Name:              "not-a-valid-repo/",
								IncludeRefRegexes: []string{"^main$"},
							},
						}},
				},
			}
			So(validateCfg(cfg), ShouldErrLike, "hosts #0 / repositories #1 / name", "does not match pattern")
		})

		Convey("reject invalid regex", func() {
			cfg := &configpb.Config{
				Hosts: []*configpb.Config_Host{
					{
						Host: "chromium.googlesource.com",
						Repositories: []*configpb.Config_Host_Repository{
							{
								Name:              "repo",
								IncludeRefRegexes: []string{"^main$", "^main($"},
							},
						}},
				},
			}
			So(validateCfg(cfg), ShouldErrLike, "hosts #0 / repositories #0 / include_ref_regexes #1", "error parsing regexp")
		})

	})
}
