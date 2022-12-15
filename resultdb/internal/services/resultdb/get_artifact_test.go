// Copyright 2020 The LUCI Authors.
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

package resultdb

import (
	"context"
	"fmt"
	"net/url"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/encoding/prototext"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/config"
	"go.chromium.org/luci/config/cfgclient"
	cfgmem "go.chromium.org/luci/config/impl/memory"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"
	"go.chromium.org/luci/server/caching"

	rdbcfg "go.chromium.org/luci/resultdb/internal/config"
	"go.chromium.org/luci/resultdb/internal/gsutil"
	"go.chromium.org/luci/resultdb/internal/testutil"
	"go.chromium.org/luci/resultdb/internal/testutil/insert"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/resultdb/rdbperms"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

var textPBMultiline = prototext.MarshalOptions{
	Multiline: true,
}

func TestValidateGetArtifactRequest(t *testing.T) {
	t.Parallel()
	Convey(`ValidateGetArtifactRequest`, t, func() {
		Convey(`Valid`, func() {
			req := &pb.GetArtifactRequest{Name: "invocations/inv/artifacts/a"}
			So(validateGetArtifactRequest(req), ShouldBeNil)
		})

		Convey(`Invalid name`, func() {
			req := &pb.GetArtifactRequest{}
			So(validateGetArtifactRequest(req), ShouldErrLike, "unspecified")
		})
	})
}

func AssertFetchURLCorrectness(ctx context.Context, a *pb.Artifact) {
	fetchURL, err := url.Parse(a.FetchUrl)
	So(err, ShouldBeNil)
	So(fetchURL.Query().Get("token"), ShouldNotBeEmpty)
	So(fetchURL.RawPath, ShouldEqual, "/"+a.Name)

	So(a.FetchUrlExpiration, ShouldNotBeNil)
	So(pbutil.MustTimestamp(a.FetchUrlExpiration), ShouldHappenWithin, 10*time.Second, clock.Now(ctx))
}

func TestGetArtifact(t *testing.T) {
	Convey(`GetArtifact`, t, func() {
		ctx := auth.WithState(testutil.SpannerTestContext(t), &authtest.FakeState{
			Identity: "user:someone@example.com",
			IdentityPermissions: []authtest.RealmPermission{
				{Realm: "testproject:testrealm", Permission: rdbperms.PermGetArtifact},
			},
		})
		srv := newTestResultDBService()

		Convey(`Permission denied`, func() {
			// Insert a Artifact.
			testutil.MustApply(ctx,
				insert.Invocation("inv", pb.Invocation_ACTIVE, map[string]interface{}{"Realm": "secretproject:testrealm"}),
				insert.Artifact("inv", "", "a", nil),
			)
			req := &pb.GetArtifactRequest{Name: "invocations/inv/artifacts/a"}
			_, err := srv.GetArtifact(ctx, req)
			So(err, ShouldHaveAppStatus, codes.PermissionDenied)
		})

		Convey(`Exists`, func() {
			// Insert a Artifact.
			testutil.MustApply(ctx,
				insert.Invocation("inv", pb.Invocation_ACTIVE, map[string]interface{}{"Realm": "testproject:testrealm"}),
				insert.Artifact("inv", "", "a", nil),
			)
			const name = "invocations/inv/artifacts/a"
			req := &pb.GetArtifactRequest{Name: name}
			art, err := srv.GetArtifact(ctx, req)
			So(err, ShouldBeNil)
			So(art.Name, ShouldEqual, name)
			So(art.ArtifactId, ShouldEqual, "a")
			So(art.FetchUrl, ShouldEqual, "https://signed-url.example.com/invocations/inv/artifacts/a")
		})

		Convey(`Exists with gcsURI`, func() {
			const realm = "testrealm"
			const project = "testproject"
			const bucket = "bucket1"
			const object = "file1.txt"
			// Insert an Artifact.
			testutil.MustApply(ctx,
				insert.Invocation("inv", pb.Invocation_ACTIVE, map[string]interface{}{"Realm": fmt.Sprintf("%s:%s", project, realm)}),
				insert.Artifact("inv", "", "a", map[string]interface{}{"GcsURI": fmt.Sprintf("gs://%s/%s", bucket, object)}),
			)
			const name = "invocations/inv/artifacts/a"
			req := &pb.GetArtifactRequest{Name: name}
			opts := testutil.GetSignedURLOptions(ctx)
			ctx := context.WithValue(ctx, gsutil.Key("signedURLOpts"), opts)

			// Set up project config.
			ctx = memory.Use(ctx)
			ctx = caching.WithEmptyProcessCache(ctx)
			ctx, _ = testclock.UseTime(ctx, testclock.TestTimeUTC)
			testProject := rdbcfg.CreatePlaceholderProjectConfig()
			So(len(testProject.RealmGcsAllowlist), ShouldEqual, 1)
			testProject.RealmGcsAllowlist[0].Realm = realm
			So(len(testProject.RealmGcsAllowlist[0].GcsBucketPrefixes), ShouldEqual, 1)
			testProject.RealmGcsAllowlist[0].GcsBucketPrefixes[0].Bucket = bucket
			So(len(testProject.RealmGcsAllowlist[0].GcsBucketPrefixes[0].AllowedPrefixes), ShouldEqual, 1)
			testProject.RealmGcsAllowlist[0].GcsBucketPrefixes[0].AllowedPrefixes[0] = object[:2]
			cfgSet := config.Set(fmt.Sprintf("projects/%s", project))
			configs := map[config.Set]cfgmem.Files{
				cfgSet: {"${appid}.cfg": textPBMultiline.Format(testProject)},
			}

			initConfig := func() {
				ctx = cfgclient.Use(ctx, cfgmem.New(configs))
				err := rdbcfg.UpdateProjects(ctx)
				So(err, ShouldBeNil)
				datastore.GetTestable(ctx).CatchupIndexes()
			}

			Convey(`Realm GCS path allowed`, func() {
				initConfig()

				art, err := srv.GetArtifact(ctx, req)
				So(err, ShouldBeNil)
				So(art.Name, ShouldEqual, name)
				So(art.ArtifactId, ShouldEqual, "a")
				So(art.FetchUrl, ShouldStartWith,
					fmt.Sprintf("https://storage.googleapis.com/%s/%s?X-Goog-Algorithm=GOOG4-RSA-SHA256&X-Goog-Credential", bucket, object))
			})

			Convey(`Realm GCS path wildcard allowed`, func() {
				initConfig()
				testProject.RealmGcsAllowlist[0].GcsBucketPrefixes[0].AllowedPrefixes[0] = "*"
				configs[cfgSet]["${appid}.cfg"] = textPBMultiline.Format(testProject)
				err := rdbcfg.UpdateProjects(ctx)
				So(err, ShouldBeNil)

				art, err := srv.GetArtifact(ctx, req)
				So(err, ShouldBeNil)
				So(art.Name, ShouldEqual, name)
				So(art.ArtifactId, ShouldEqual, "a")
				So(art.FetchUrl, ShouldStartWith,
					fmt.Sprintf("https://storage.googleapis.com/%s/%s?X-Goog-Algorithm=GOOG4-RSA-SHA256&X-Goog-Credential", bucket, object))
			})

			Convey(`Realm GCS path not allowed`, func() {
				initConfig()
				testProject.RealmGcsAllowlist[0].GcsBucketPrefixes[0].AllowedPrefixes[0] = "other"
				configs[cfgSet]["${appid}.cfg"] = textPBMultiline.Format(testProject)
				err := rdbcfg.UpdateProjects(ctx)
				So(err, ShouldBeNil)

				art, err := srv.GetArtifact(ctx, req)
				So(art, ShouldBeNil)
				So(err, ShouldErrLike,
					fmt.Sprintf("artifact: %s is not allowed to access object: %s in bucket: %s", name, object, bucket))
			})

			Convey(`Realm GCS no config not allowed`, func() {
				initConfig()
				testProject.RealmGcsAllowlist[0].GcsBucketPrefixes[0].AllowedPrefixes[0] = "other"
				delete(configs[cfgSet], "${appid}.cfg")
				err := rdbcfg.UpdateProjects(ctx)
				So(err, ShouldBeNil)

				art, err := srv.GetArtifact(ctx, req)
				So(art, ShouldBeNil)
				So(err, ShouldErrLike,
					fmt.Sprintf("failed to get project config for project: %s", project))
			})
		})

		Convey(`Does not exist`, func() {
			testutil.MustApply(ctx,
				insert.Invocation("inv", pb.Invocation_ACTIVE, map[string]interface{}{"Realm": "testproject:testrealm"}))
			req := &pb.GetArtifactRequest{Name: "invocations/inv/artifacts/a"}
			_, err := srv.GetArtifact(ctx, req)
			So(err, ShouldHaveAppStatus, codes.NotFound, "invocations/inv/artifacts/a not found")
		})
		Convey(`Invocation does not exist`, func() {
			req := &pb.GetArtifactRequest{Name: "invocations/inv/artifacts/a"}
			_, err := srv.GetArtifact(ctx, req)
			So(err, ShouldHaveAppStatus, codes.NotFound, "invocations/inv not found")
		})
	})
}
