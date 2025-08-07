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

// Package bcid implement a client to interact with bcid related services and
// logged calls to BigQuery table.
package bcid

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/bqlog"

	cipdapi "go.chromium.org/luci/cipd/api/cipd/v1"
	"go.chromium.org/luci/cipd/appengine/impl/bcid/api"
	"go.chromium.org/luci/cipd/appengine/impl/model"
	"go.chromium.org/luci/cipd/common"
)

func init() {
	bqlog.RegisterSink(bqlog.Sink{
		Prototype: &api.VerifySoftwareArtifactLogEntry{},
		Table:     "bcid",
	})
}

<<<<<<< PATCH SET (3febdc74524587331b91b725a672f3ffb9623417 cipd: call VerifySoftwareArtifact when attestation bundle at)
type Client interface {
	Register(f *flag.FlagSet)
	Init(ctx context.Context) error
	VerifySoftwareArtifact(ctx context.Context, inst *model.Instance, bundle string) (vsa string)
}

func NewClient() Client {
	return &client{}
}

// Client is a bcid client for invoking Exit Gate API.
type client struct {
	softwareVerifierHost string
	resourcePrefix       string

	softwareVerifierUrl *url.URL

	client *http.Client
	bqlog  func(ctx context.Context, m proto.Message)
}

// Register registers bcid client configs as CLI flags.
func (c *client) Register(f *flag.FlagSet) {
	f.StringVar(
		&c.softwareVerifierHost,
		"bcid-software-verifier-host",
		c.softwareVerifierHost,
		"The host of the VerifySoftwareArtifact API. If empty, VerifySoftwareArtifact for Exit Gate will not be called.",
	)
	f.StringVar(
		&c.resourcePrefix,
		"bcid-resource-prefix",
		c.resourcePrefix,
		"The prefix for bcid resource uri. e.g. cipd_package://chrome-infra-packages.appspot.com",
	)
}

// Init prepares the bcid client based on the parsed configs. It should only be
// called exactly once.
func (c *client) Init(ctx context.Context) error {
	if c.softwareVerifierHost == "" {
		if c.resourcePrefix != "" {
			return fmt.Errorf("-bcid-resource-prefix must be set with -bcid-software-verifier-host")
		}
		return nil
	}

	// Regulize the prefix to "scheme://<optional>".
	if !strings.HasSuffix(c.resourcePrefix, "://") {
		c.resourcePrefix = strings.TrimRight(c.resourcePrefix, "/")
	}
	// Regulize the host.
	u, err := url.Parse(c.softwareVerifierHost)
	if err != nil {
		return fmt.Errorf("bad -bcid-software-verifier-host: %w", err)
	}
	// Parse the api endpoint.
	u, err = url.Parse(fmt.Sprintf("https://%s/v1/software-artifact-verification-requests", u.Host))
	if err != nil {
		return fmt.Errorf("bad -bcid-software-verifier-host: %w", err)
	}
	c.softwareVerifierUrl = u

	if c.client == nil {
		tr, err := auth.GetRPCTransport(ctx, auth.AsSelf, auth.WithScopes(
			"https://www.googleapis.com/auth/cloud-platform",
			"https://www.googleapis.com/auth/bcid_verify",
		))
		if err != nil {
			return fmt.Errorf("failed to get authenticating transport: %w", err)
		}
		c.client = &http.Client{Transport: tr}
	}
	if c.bqlog == nil {
		c.bqlog = bqlog.Log
	}
	return nil
}

// VerifySoftwareArtifact calls bcid VerifySoftwareArtifact API with the bundle
// provided. It returns the Verification Summary Attestation (VSA) if succeeded.
// Errors and detailed logs will be recorded in BigQuery Table.
func (c *client) VerifySoftwareArtifact(ctx context.Context, inst *model.Instance, bundle string) (vsa string) {
||||||| BASE      (707f9726e0b80fe47cac7fcf2c5d4d22cf575b77 LUCI UI: Create component gallery page with CodeMirrorEditor)
=======
// Client is a bcid client for invoking Exit Gate API.
type Client struct {
	softwareVerifierHost string
	resourcePrefix       string

	softwareVerifierUrl *url.URL

	client *http.Client
	bqlog  func(ctx context.Context, m proto.Message)
}

// Register registers bcid client configs as CLI flags.
func (c *Client) Register(f *flag.FlagSet) {
	f.StringVar(
		&c.softwareVerifierHost,
		"bcid-software-verifier-host",
		c.softwareVerifierHost,
		"The host of the VerifySoftwareArtifact API. If empty, VerifySoftwareArtifact for Exit Gate will not be called.",
	)
	f.StringVar(
		&c.resourcePrefix,
		"bcid-resource-prefix",
		c.resourcePrefix,
		"The prefix for bcid resource uri. e.g. cipd_package://chrome-infra-packages.appspot.com",
	)
}

// Init prepares the bcid client based on the parsed configs. It should only be
// called exactly once.
func (c *Client) Init(ctx context.Context) error {
	if c.softwareVerifierHost == "" {
		if c.resourcePrefix != "" {
			return fmt.Errorf("-bcid-resource-prefix must be set with -bcid-software-verifier-host")
		}
		return nil
	}

	// Regulize the prefix to "scheme://<optional>".
	if !strings.HasSuffix(c.resourcePrefix, "://") {
		c.resourcePrefix = strings.TrimRight(c.resourcePrefix, "/")
	}
	// Regulize the host.
	u, err := url.Parse(c.softwareVerifierHost)
	if err != nil {
		return fmt.Errorf("bad -bcid-software-verifier-host: %w", err)
	}
	// Parse the api endpoint.
	u, err = url.Parse(fmt.Sprintf("https://%s/v1/software-artifact-verification-requests", u.Host))
	if err != nil {
		return fmt.Errorf("bad -bcid-software-verifier-host: %w", err)
	}
	c.softwareVerifierUrl = u

	if c.client == nil {
		tr, err := auth.GetRPCTransport(ctx, auth.AsSelf, auth.WithScopes(
			"https://www.googleapis.com/auth/cloud-platform",
			"https://www.googleapis.com/auth/bcid_verify",
		))
		if err != nil {
			return fmt.Errorf("failed to get authenticating transport: %w", err)
		}
		c.client = &http.Client{Transport: tr}
	}
	if c.bqlog == nil {
		c.bqlog = bqlog.Log
	}
	return nil
}

// VerifySoftwareArtifact calls bcid VerifySoftwareArtifact API with the bundle
// provided. It returns the Verification Summary Attestation (VSA) if succeeded.
// Errors and detailed logs will be recorded in BigQuery Table.
func (c *Client) VerifySoftwareArtifact(ctx context.Context, inst *model.Instance, bundle string) (vsa string) {
>>>>>>> BASE      (a6d1bb565d3d7d5310871d4b16e927ac98063504 cipd: call VerifySoftwareArtifact when attestation bundle at)
	if c.softwareVerifierHost == "" {
		return
	}

	uri := c.resourcePrefix + "/" + inst.Package.StringID()
	logEntry := &api.VerifySoftwareArtifactLogEntry{
		Package:     inst.Package.StringID(),
		Instance:    inst.InstanceID,
		ResourceUri: uri,
	}
	defer c.bqlog(ctx, logEntry)

	digests := make(map[string]string)
	switch obj := common.InstanceIDToObjectRef(inst.InstanceID); obj.HashAlgo {
	case cipdapi.HashAlgo_SHA1:
		digests["sha1"] = obj.HexDigest
	case cipdapi.HashAlgo_SHA256:
		digests["sha256"] = obj.HexDigest
	}

	req := &api.VerifySoftwareArtifactRequest{
		ResourceToVerify: uri,
		ArtifactInfo: &api.ArtifactInfo{
			Attestations: []string{bundle},
			Artifacts:    []*api.ArtifactInfo_ArtifactDescriptor{{Digests: digests}},
		},
		Context: &api.VerificationContext{
			EnforcementPointName: "cipd",
			VerificationPurpose:  api.VerificationContext_VERIFY_FOR_LOGGING,
			OccurrenceStage:      api.VerificationContext_OBSERVED,
		},
	}

	if err := func() error {
		b, err := protojson.MarshalOptions{Indent: "\t"}.Marshal(req)
		if err != nil {
			return fmt.Errorf("failed to marshal requst: %w: %s", err, req)
		}

		r, err := c.client.Do(&http.Request{
			Method: http.MethodPost,
			URL:    c.softwareVerifierUrl,
			Header: http.Header{
				"Content-Type": {"application/json"},
			},
			Body: io.NopCloser(bytes.NewReader(b)),
		})
		if err != nil {
			return fmt.Errorf("failed to send requst: %w", err)
		}
		defer r.Body.Close()

		if b, err = io.ReadAll(r.Body); err != nil {
			return fmt.Errorf("failed to read body: %w", err)
		}
		if r.StatusCode != http.StatusOK {
			return fmt.Errorf("api returns error: %s: %s", r.Status, string(b))
		}

		var resp api.VerifySoftwareArtifactResponse
		if err := protojson.Unmarshal(b, &resp); err != nil {
			return fmt.Errorf("failed to unmarshal response: %w: %s", err, string(b))
		}

		logEntry.Allowed = resp.Allowed
		logEntry.RejectionMessage = resp.RejectionMessage
		vsa = resp.VerificationSummary
		return nil
	}(); err != nil {
		logEntry.ErrorMessage = err.Error()
		return
	}

	return
}
