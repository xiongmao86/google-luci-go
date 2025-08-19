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

package slsa

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/check"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cipd/appengine/impl/model"
	"go.chromium.org/luci/cipd/appengine/impl/slsa/api"
	"go.chromium.org/luci/cipd/appengine/impl/testutil"
)

func TestSLSAClient(t *testing.T) {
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
		clt := &client{
			client: server.Client(),
			bqlog: func(ctx context.Context, m proto.Message) {
				logEntry = m.(*api.VerifySoftwareArtifactLogEntry)
			},
		}

		t.Run("noop", func(t *ftt.Test) {
			assert.Loosely(t, clt.Init(ctx), should.BeNil)
			vsa := clt.VerifySoftwareArtifact(ctx, makeInst("a/b", strings.Repeat("a", 40)), "{}")
			check.Loosely(t, vsa, should.BeEmpty)
			check.Loosely(t, logEntry, should.BeNil)
		})

		clt.resourcePrefix = "cipd_package://test/"

		t.Run("prefix without host", func(t *ftt.Test) {
			check.Loosely(t, clt.Init(ctx), should.ErrLike(
				"-slsa-resource-prefix must be set with -software-verifier-host"))
		})

		t.Run("bad host", func(t *ftt.Test) {
			clt.softwareVerifierHost = "https://bad^host"
			check.Loosely(t, clt.Init(ctx), should.ErrLike(
				"bad -software-verifier-host"))
		})

		clt.softwareVerifierHost = server.URL

		t.Run("bad prefix", func(t *ftt.Test) {
			clt.resourcePrefix = "cipd_package://test"
			check.Loosely(t, clt.Init(ctx), should.ErrLike(
				"bad -slsa-resource-prefix"))
		})

		t.Run("ok", func(t *ftt.Test) {
			resp = &api.VerifySoftwareArtifactResponse{
				Allowed:             true,
				VerificationSummary: "vsa content",
			}
			assert.Loosely(t, clt.Init(ctx), should.BeNil)
			vsa := clt.VerifySoftwareArtifact(ctx, makeInst("a/b", strings.Repeat("a", 40)), "{}")
			check.That(t, vsa, should.Equal("vsa content"))
			check.That(t, logEntry, should.Match(&api.VerifySoftwareArtifactLogEntry{
				Package:     "a/b",
				Instance:    strings.Repeat("a", 40),
				ResourceUri: "cipd_package://test/a/b",
				Allowed:     true,
				Timestamp:   clock.Now(ctx).UnixMicro(),
			}))
		})

		t.Run("failed", func(t *ftt.Test) {
			resp = nil
			assert.Loosely(t, clt.Init(ctx), should.BeNil)
			vsa := clt.VerifySoftwareArtifact(ctx, makeInst("a/b", strings.Repeat("a", 40)), "{}")
			check.Loosely(t, vsa, should.BeEmpty)
			check.That(t, logEntry, should.Match(&api.VerifySoftwareArtifactLogEntry{
				Package:      "a/b",
				Instance:     strings.Repeat("a", 40),
				ResourceUri:  "cipd_package://test/a/b",
				ErrorMessage: "api returns error: 500 Internal Server Error: msg",
				Timestamp:    clock.Now(ctx).UnixMicro(),
			}))
		})
	})
}
