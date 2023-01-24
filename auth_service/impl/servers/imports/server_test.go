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

package imports

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/auth_service/testdata"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"
	"go.chromium.org/luci/server/router"

	"github.com/julienschmidt/httprouter"
	. "github.com/smartystreets/goconvey/convey"
)

func TestIngestTarball(t *testing.T) {
	t.Parallel()

	callEndpoint := func(ctx context.Context, tarballName string, body io.ReadCloser) []byte {
		rw := httptest.NewRecorder()

		rctx := &router.Context{
			Context: ctx,
			Writer:  rw,
			Request: &http.Request{
				Method: "PUT",
				Body:   body,
			},
			Params: []httprouter.Param{
				{
					Key:   "tarballName",
					Value: tarballName,
				},
			},
		}

		err := HandleTarballIngestHandler(rctx)
		So(err, ShouldBeNil)
		return rw.Body.Bytes()
	}

	ctx := auth.WithState(memory.Use(context.Background()), &authtest.FakeState{
		Identity: "user:test-user@example.com",
	})

	datastore.Put(ctx, &model.GroupImporterConfig{
		Kind: "GroupImporterConfig",
		ID:   "config",
		ConfigProto: `
		tarball_upload {
			name: "test_groups.tar.gz"
			authorized_uploader: "test-user@example.com"
			systems: "test"
		}
		`,
		ConfigRevision: []byte("some-config-revision"),
		ModifiedBy:     "some-user@example.com",
		ModifiedTS:     time.Date(2021, time.August, 16, 12, 20, 0, 0, time.UTC),
	})

	datastore.Put(ctx, &model.AuthDBSnapshotLatest{
		Kind:         "AuthDBSnapshotLatest",
		ID:           "latest",
		AuthDBRev:    42,
		AuthDBSha256: "test-sha",
		ModifiedTS:   time.Date(2021, time.August, 16, 12, 20, 0, 0, time.UTC),
	})

	Convey("Test tarball", t, func() {

		tarfile := testdata.BuildTargz(map[string][]byte{
			"at_root":      []byte("a\nb"),
			"test/group-1": []byte("a@example.com\nb@example.com"),
			"test/group-2": []byte("a@example.com\nb@example.com"),
		})

		res := callEndpoint(ctx, "test_groups.tar.gz", io.NopCloser(bytes.NewReader(tarfile)))
		So(res, ShouldResemble, nil)
		// get config
		//

	})
}
