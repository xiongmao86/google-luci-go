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

// Package slsa implement a client to interact with slsa related services and
// logged calls to BigQuery table.
package slsa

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

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/bqlog"

	cipdapi "go.chromium.org/luci/cipd/api/cipd/v1"
	"go.chromium.org/luci/cipd/appengine/impl/model"
	"go.chromium.org/luci/cipd/appengine/impl/slsa/api"
	"go.chromium.org/luci/cipd/common"
)

func init() {
	bqlog.RegisterSink(bqlog.Sink{
		Prototype: &api.VerifySoftwareArtifactLogEntry{},
		Table:     "slsa",
	})
}

type Client interface {
	// Register registers bcid client configs as CLI flags.
	Register(f *flag.FlagSet)

	// Init prepares the bcid client based on the parsed configs. It should only be
	// called exactly once.
	Init(ctx context.Context) error

	// VerifySoftwareArtifact calls bcid VerifySoftwareArtifact API with the bundle
	// provided. It returns the Verification Summary Attestation (VSA) if succeeded.
	// Errors and detailed logs will be recorded in BigQuery Table.
	VerifySoftwareArtifact(ctx context.Context, inst *model.Instance, bundle string) (vsa string)
}

// NewClient creates a bcid.Client for invoking Exit Gate API. It needs to
// call Init() after arguments parsed.
func NewClient() Client {
	return &client{}
}

// Client is a slsa client for invoking Exit Gate API.
type client struct {
	softwareVerifierHost string
	resourcePrefix       string

	softwareVerifierUrl *url.URL

	client *http.Client
	bqlog  func(ctx context.Context, m proto.Message)
}

// Register registers slsa client configs as CLI flags.
func (c *client) Register(f *flag.FlagSet) {
	f.StringVar(
		&c.softwareVerifierHost,
		"slsa-software-verifier-host",
		c.softwareVerifierHost,
		"The host of the VerifySoftwareArtifact API. If empty, VerifySoftwareArtifact for Exit Gate will not be called.",
	)
	f.StringVar(
		&c.resourcePrefix,
		"slsa-resource-prefix",
		c.resourcePrefix,
		"The prefix for slsa resource uri. e.g. cipd_package://chrome-infra-packages.appspot.com",
	)
}

// Init prepares the slsa client based on the parsed configs. It should only be
// called exactly once.
func (c *client) Init(ctx context.Context) error {
	if c.softwareVerifierHost == "" {
		if c.resourcePrefix != "" {
			return fmt.Errorf("-slsa-resource-prefix must be set with -slsa-software-verifier-host")
		}
		return nil
	}

	// Normalize the prefix to "scheme://<optional>".
	if !strings.HasSuffix(c.resourcePrefix, "://") {
		c.resourcePrefix = strings.TrimRight(c.resourcePrefix, "/")
	}
	// Normalize the host.
	u, err := url.Parse(c.softwareVerifierHost)
	if err != nil {
		return fmt.Errorf("bad -slsa-software-verifier-host: %w", err)
	}
	// Parse the api endpoint.
	u, err = url.Parse(fmt.Sprintf("https://%s/v1/software-artifact-verification-requests", u.Host))
	if err != nil {
		return fmt.Errorf("bad -slsa-software-verifier-host: %w", err)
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

// VerifySoftwareArtifact calls slsa VerifySoftwareArtifact API with the
// attestation bundle provided, see:
// https://github.com/in-toto/attestation/blob/main/spec/v1/bundle.md
// It returns the Verification Summary Attestation (VSA) if succeeded, see:
// https://slsa.dev/spec/v0.1/verification_summary
//
// Errors and detailed logs will be recorded in BigQuery Table.
func (c *client) VerifySoftwareArtifact(ctx context.Context, inst *model.Instance, bundle string) string {
	if c.softwareVerifierHost == "" {
		return ""
	}

	uri := c.resourcePrefix + "/" + inst.Package.StringID()
	logEntry := &api.VerifySoftwareArtifactLogEntry{
		Package:     inst.Package.StringID(),
		Instance:    inst.InstanceID,
		ResourceUri: uri,
		Timestamp:   clock.Now(ctx).UnixMicro(),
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

	resp, err := c.callVerifySoftwareArtifact(ctx, req)
	if err != nil {
		logEntry.ErrorMessage = err.Error()
		return ""
	}
	logEntry.Allowed = resp.Allowed
	logEntry.RejectionMessage = resp.RejectionMessage

	return resp.VerificationSummary
}

func (c *client) callVerifySoftwareArtifact(ctx context.Context, r *api.VerifySoftwareArtifactRequest) (*api.VerifySoftwareArtifactResponse, error) {
	b, err := protojson.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal requst: %w: %s", err, r)
	}

	req := &http.Request{
		Method: http.MethodPost,
		URL:    c.softwareVerifierUrl,
		Header: http.Header{
			"Content-Type": {"application/json"},
		},
		Body: io.NopCloser(bytes.NewReader(b)),
	}
	resp, err := c.client.Do(req.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("failed to send requst: %w", err)
	}
	defer resp.Body.Close()

	if b, err = io.ReadAll(resp.Body); err != nil {
		return nil, fmt.Errorf("failed to read body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("api returns error: %s: %s", resp.Status, string(b))
	}

	var ret api.VerifySoftwareArtifactResponse
	if err := protojson.Unmarshal(b, &ret); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w: %s", err, string(b))
	}
	return &ret, nil
}
