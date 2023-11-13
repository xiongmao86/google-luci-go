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

package config

import (
	"context"
	"os"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"google.golang.org/protobuf/encoding/prototext"

	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/config/validation"
	configpb "go.chromium.org/luci/resultdb/proto/config"
)

func TestProjectConfigValidator(t *testing.T) {
	t.Parallel()

	validate := func(cfg *configpb.ProjectConfig) error {
		c := validation.Context{Context: context.Background()}
		validateProjectConfig(&c, cfg)
		return c.Finalize()
	}

	Convey("config template is valid", t, func() {
		content, err := os.ReadFile(
			"../../configs/projects/chromeos/luci-resultdb-dev-template.cfg",
		)
		So(err, ShouldBeNil)
		cfg := &configpb.ProjectConfig{}
		So(prototext.Unmarshal(content, cfg), ShouldBeNil)
		So(validate(cfg), ShouldBeNil)
	})

	Convey("valid config is valid", t, func() {
		cfg := CreatePlaceholderProjectConfig()
		So(validate(cfg), ShouldBeNil)
	})

	Convey("invalid config", t, func() {
		cfg := CreatePlaceholderProjectConfig()
		Convey("user is specified more than once", func() {
			cfg.GcsAllowlist = append(cfg.GcsAllowlist,
				&configpb.GcsAllowList{
					User: "user:test@test.com",
				},
				&configpb.GcsAllowList{
					User: "user:test@test.com",
				})
			So(validate(cfg), ShouldErrLike, "user: user:test@test.com is configured more than once")
		})
	})

	Convey("GCS allow list", t, func() {
		cfg := CreatePlaceholderProjectConfig()
		So(cfg.GcsAllowlist, ShouldNotBeNil)
		So(len(cfg.GcsAllowlist), ShouldEqual, 1)
		So(len(cfg.GcsAllowlist[0].Buckets), ShouldEqual, 1)
		realmGCSAllowlist := cfg.GcsAllowlist[0]

		Convey("user", func() {
			Convey("must be specified", func() {
				realmGCSAllowlist.User = ""
				So(validate(cfg), ShouldNotBeNil)
			})
			Convey("invalid", func() {
				realmGCSAllowlist.User = "a:b"
				So(validate(cfg), ShouldNotBeNil)
			})
			Convey("valid", func() {
				realmGCSAllowlist.User = "user:test@test.com"
				So(validate(cfg), ShouldBeNil)
			})
		})

		Convey("GCS buckets", func() {
			Convey("bucket", func() {
				Convey("must be specified", func() {
					realmGCSAllowlist.Buckets[0] = ""
					So(validate(cfg), ShouldErrLike, "empty bucket is not allowed")
				})
				Convey("invalid", func() {
					realmGCSAllowlist.Buckets[0] = "b"
					So(validate(cfg), ShouldErrLike, `invalid bucket: "b"`)
				})
				Convey("valid", func() {
					realmGCSAllowlist.Buckets[0] = "bucket"
					So(validate(cfg), ShouldBeNil)
				})
			})
		})
	})
}
