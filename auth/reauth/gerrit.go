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

package reauth

import (
	"context"
	"net/http"

	"go.chromium.org/luci/common/api/gerrit"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/git/creds"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
)

// supportedHosts contains Gerrit hosts that support ReAuth and the "Check Rapt" API.
//
// Used to short circuit checks.
var supportedHosts = map[string]bool{
	"chromium.googlesource.com": true,
}

type CheckResult struct {
	Host    string // Gerrit host for the result
	Project string // Project/repo for the result

	// Specific ref in repo that the result applies to.
	// Optional; if missing, result applies to all refs in project.
	Ref string

	// Whether a RAPT is needed to upload to this project/ref.
	NeedsRAPT bool

	// Whether the request included a valid RAPT.
	HasValidRAPT bool
}

// CheckGerrit checks whether the user needs ReAuth to access Gerrit.
//
// The HTTP client should be authenticated with OAuth credentials with
// Gerrit and ReAuth scopes.
func CheckGerrit(ctx context.Context, c *http.Client, attrs *creds.Attrs) (*CheckResult, error) {
	if !supportedHosts[attrs.Host] {
		return nil, nil
	}
	res := CheckResult{
		Host:    attrs.Host,
		Project: attrs.Path,
	}
	gc, err := gerrit.NewRESTClient(c, res.Host, true)
	if err != nil {
		return nil, errors.Annotate(err, "needs ReAuth").Err()
	}
	resp, err := gc.CheckRapt(ctx, &gerritpb.CheckRaptRequest{Project: res.Project})
	if err != nil {
		return nil, errors.Annotate(err, "needs ReAuth").Err()
	}
	res.NeedsRAPT = resp.GetRaptRequired()
	res.HasValidRAPT = resp.GetHasValidRapt()
	return &res, nil
}

// XXXXXXXXXXXXXXXXXXXXXXXx cache

// NeedsReAuth checks whether the user needs ReAuth to access Gerrit.
//
// The HTTP client should be authenticated with OAuth credentials with
// Gerrit and ReAuth scopes.
func NeedsReAuth(ctx context.Context, c *http.Client, attrs *creds.Attrs) (bool, error) {
	if !supportedHosts[attrs.Host] {
		return false, nil
	}
	gc, err := gerrit.NewRESTClient(c, attrs.Host, true)
	if err != nil {
		return false, errors.Annotate(err, "needs ReAuth").Err()
	}
	resp, err := gc.CheckRapt(ctx, &gerritpb.CheckRaptRequest{Project: attrs.Path})
	if err != nil {
		return false, errors.Annotate(err, "needs ReAuth").Err()
	}
	return resp.GetRaptRequired(), nil
}
