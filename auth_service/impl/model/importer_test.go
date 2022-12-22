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

package model

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"testing"

	"go.chromium.org/luci/auth_service/api/configspb"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"

	. "github.com/smartystreets/goconvey/convey"
)

func testGroupImporterConfig() *GroupImporterConfig {
	return &GroupImporterConfig{
		Kind: "GroupImporterConfig",
		ID:   "config",
		ConfigProto: `
			# Schema for this file:
			# https://luci-config.appspot.com/schemas/services/chrome-infra-auth:imports.cfg
			# See GroupImporterConfig message.

			# Groups pushed by //depot/google3/googleclient/chrome/infra/groups_push_cron/
			#
			# To add new groups, see README.md there.

			tarball_upload {
			name: "test_groups.tar.gz"
			authorized_uploader: "test-push-cron@system.example.com"
			systems: "tst"
			}

			tarball_upload {
			name: "example_groups.tar.gz"
			authorized_uploader: "another-push-cron@system.example.com"
			systems: "examp"
			}
		`,
		ConfigRevision: []byte("some-config-revision"),
		ModifiedBy:     "some-user@example.com",
		ModifiedTS:     testModifiedTS,
	}
}
func TestGroupImporterConfigModelOperations(t *testing.T) {
	t.Parallel()
	ctx := memory.Use(context.Background())

	Convey("testing GetGroupImporterConfig", t, func() {
		groupCfg := testGroupImporterConfig()

		_, err := GetGroupImporterConfig(ctx)
		So(err, ShouldEqual, datastore.ErrNoSuchEntity)

		So(datastore.Put(ctx, groupCfg), ShouldBeNil)

		actual, err := GetGroupImporterConfig(ctx)
		So(err, ShouldBeNil)
		So(actual, ShouldResemble, groupCfg)
	})

	Convey("testing UpdateGroupImporterConfig", t, func() {
		groupsCfgProto := &configspb.GroupImporterConfig{
			Tarball: []*configspb.GroupImporterConfig_TarballEntry{
				{
					Url: "aeuaoeuaeu",
					OauthScopes: []string{
						"aeu",
					},
					Domain: "aeuaeuaou",
					Systems: []string{
						"aoeua",
					},
					Groups: []string{
						"aoeuao",
					},
				},
			},
			Plainlist:     []*configspb.GroupImporterConfig_PlainlistEntry{},
			TarballUpload: []*configspb.GroupImporterConfig_TarballUploadEntry{},
		}

		So(UpdateGroupImporterConfig(ctx, groupsCfgProto), ShouldBeNil)
	})
}

func TestLoadTarball(t *testing.T) {
	t.Parallel()
	ctx := auth.WithState(memory.Use(context.Background()), &authtest.FakeState{
		Identity: "user:test-push-cron@system.example.com",
	})

	t.Cleanup(cleanupFunc)

	Convey("", t, func() {
		bundle, err := buildTargz(map[string]string{
			"ldap/group-a": "a\nb",
			"ldap/group-b": "a\nb",
		}, "test.tar.gz")

		g := testGroupImporterConfig()
		m, err := g.ingestTarball(ctx, "test_groups.tar.gz", bytes.NewReader(bundle))
		So(m, ShouldBeNil)
		So(err, ShouldBeNil)
		So(bundle, ShouldBeNil)
	})
}

func buildTargz(files map[string]string, tarFile string) ([]byte, error) {
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)

	tw := tar.NewWriter(gzw)
	defer tw.Close()

	for name, body := range files {
		hdr := &tar.Header{
			Name: name,
			Mode: 0600,
			Size: int64(len(body)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, err
		}

		if _, err := tw.Write([]byte(body)); err != nil {
			return nil, err
		}
	}

	// There is an issue with deferring the close where it is buggy, so I had to manually flush it
	gzw.Flush()
	gzw.Close()
	return buf.Bytes(), nil
}

func cleanupFunc() {

}
