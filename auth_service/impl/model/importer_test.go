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

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/auth_service/api/configspb"
	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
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
	ctx := memory.Use(context.Background())
	t.Cleanup(cleanupFunc)
	Convey("testing loadTarball", t, func() {
		Convey("invalid tarball bad identity", func() {
			bundle := buildTargz(map[string]string{
				"at_root":      "a\nb",
				"ldap/group-a": "a\n!!!!!!",
			})
			_, err := loadTarball(ctx, bytes.NewReader(bundle), "example.com", []string{"ldap"}, []string{"ldap/group-a", "ldap/group-b"})
			So(err, ShouldErrLike, `auth: bad value "!!!!!!@example.com" for identity kind "user"`)
		})
		Convey("valid tarball with skippable files", func() {
			bundle := buildTargz(map[string]string{
				"at_root":             "a\nb",
				"ldap/ bad name":      "a\nb",
				"ldap/group-a":        "a\nb",
				"ldap/group-b":        "a\nb",
				"ldap/group-c":        "a\nb",
				"ldap/deeper/group-a": "a\nb",
				"not-ldap/group-a":    "a\nb",
			})
			m, err := loadTarball(ctx, bytes.NewReader(bundle), "example.com", []string{"ldap"}, []string{"ldap/group-a", "ldap/group-b"})
			So(err, ShouldBeNil)
			aIdent, _ := identity.MakeIdentity("user:a@example.com")
			bIdent, _ := identity.MakeIdentity("user:b@example.com")
			So(m, ShouldResemble, map[string]map[string][]identity.Identity{
				"ldap": {
					"ldap/group-a": {
						aIdent,
						bIdent,
					},
					"ldap/group-b": {
						aIdent,
						bIdent,
					},
				},
			})
		})
	})
}

func TestIngestTarball(t *testing.T) {

}
func buildTargz(files map[string]string) []byte {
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
			return nil
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			return nil
		}
	}
	gzw.Flush()
	gzw.Close()
	return buf.Bytes()
}
func cleanupFunc() {
}
