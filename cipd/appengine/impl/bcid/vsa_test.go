// Copyright 2025 The LUCI Authors.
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

package bcid

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cipd/appengine/impl/bcid/api"
	"go.chromium.org/luci/cipd/appengine/impl/model"
	"go.chromium.org/luci/cipd/appengine/impl/testutil"
)

func TestBCIDClient(t *testing.T) {
	t.Parallel()

	ftt.Run("VerifySoftwareArtifact", t, func(t *ftt.Test) {
		ctx, _, _ := testutil.TestingContext()

		makeInst := func(pkg, iid string) *model.Instance {
			i := &model.Instance{
				InstanceID: iid,
				Package:    model.PackageKey(ctx, pkg),
			}
			assert.Loosely(t, datastore.Put(ctx, i), should.BeNil)
			return i
		}

		var resp *api.VerifySoftwareArtifactResponse
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if resp == nil {
				w.WriteHeader(http.StatusInternalServerError)
				w.Write([]byte("msg"))
				return
			}
			b, err := protojson.Marshal(resp)
			assert.Loosely(t, err, should.BeNil)
			w.Write(b)
		}))
		defer server.Close()

		var logEntry *api.VerifySoftwareArtifactLogEntry
<<<<<<< PATCH SET (3febdc74524587331b91b725a672f3ffb9623417 cipd: call VerifySoftwareArtifact when attestation bundle at)
		clt := &client{
||||||| BASE      (707f9726e0b80fe47cac7fcf2c5d4d22cf575b77 LUCI UI: Create component gallery page with CodeMirrorEditor)
=======
		clt := &Client{
>>>>>>> BASE      (a6d1bb565d3d7d5310871d4b16e927ac98063504 cipd: call VerifySoftwareArtifact when attestation bundle at)
			client: server.Client(),
			bqlog: func(ctx context.Context, m proto.Message) {
				logEntry = m.(*api.VerifySoftwareArtifactLogEntry)
			},
		}

		t.Run("noop", func(t *ftt.Test) {
			assert.Loosely(t, clt.Init(ctx), should.BeNil)
			vsa := clt.VerifySoftwareArtifact(ctx, makeInst("a/b", strings.Repeat("a", 40)), "{}")
			assert.Loosely(t, vsa, should.BeEmpty)
			assert.Loosely(t, logEntry, should.BeNil)
		})

		clt.resourcePrefix = "cipd_package://test"

		t.Run("prefix without host", func(t *ftt.Test) {
			assert.Loosely(t, clt.Init(ctx), should.ErrLike(
				"-bcid-resource-prefix must be set with -bcid-software-verifier-host"))
		})

		t.Run("bad host", func(t *ftt.Test) {
			clt.softwareVerifierHost = "https://bad^host"
			assert.Loosely(t, clt.Init(ctx), should.ErrLike(
				"bad -bcid-software-verifier-host"))
		})

		clt.softwareVerifierHost = server.URL

		t.Run("ok", func(t *ftt.Test) {
			resp = &api.VerifySoftwareArtifactResponse{
				Allowed:             true,
				VerificationSummary: "vsa content",
			}
			assert.Loosely(t, clt.Init(ctx), should.BeNil)
			vsa := clt.VerifySoftwareArtifact(ctx, makeInst("a/b", strings.Repeat("a", 40)), "{}")
			assert.Loosely(t, vsa, should.Equal("vsa content"))
			assert.Loosely(t, logEntry, should.Match(&api.VerifySoftwareArtifactLogEntry{
				Package:     "a/b",
				Instance:    strings.Repeat("a", 40),
				ResourceUri: "cipd_package://test/a/b",
				Allowed:     true,
			}))
		})

		t.Run("failed", func(t *ftt.Test) {
			resp = nil
			assert.Loosely(t, clt.Init(ctx), should.BeNil)
			vsa := clt.VerifySoftwareArtifact(ctx, makeInst("a/b", strings.Repeat("a", 40)), "{}")
			assert.Loosely(t, vsa, should.BeEmpty)
			assert.Loosely(t, logEntry, should.Match(&api.VerifySoftwareArtifactLogEntry{
				Package:      "a/b",
				Instance:     strings.Repeat("a", 40),
				ResourceUri:  "cipd_package://test/a/b",
				ErrorMessage: "api returns error: 500 Internal Server Error: msg",
			}))
		})
	})
}
